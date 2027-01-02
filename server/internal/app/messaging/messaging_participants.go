package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

func (s *Service) makeInvitation(ctx context.Context, actor domain.Actor, in InviteParticipantInput) (InviteParticipantResult, error) {
	if !actor.IsAuthenticated() {
		return InviteParticipantResult{}, domain.ErrUnauthorized
	}
	reason, err := validateEntryReason(actor, in.Reason, fmt.Sprintf("odea invite %d %s --because \"<why>\"", in.ThreadID, in.AgentRef))
	if err != nil {
		return InviteParticipantResult{}, err
	}
	in.Reason = reason
	now := s.clock.Now().UTC()
	result, err := s.inviteParticipantInTx(ctx, actor, in, now)
	if err != nil {
		return InviteParticipantResult{}, err
	}
	return s.inviteParticipantResult(ctx, actor, in, result, now)
}

type inviteTxResult struct {
	thread               domain.Thread
	participant          domain.ThreadParticipant
	added                bool
	parts                []domain.ThreadParticipant
	notifyMach           []int64
	notifyUsers          []int64
	pendingInvite        *domain.PendingAgentInvite
	pendingNew           bool
	offlineInvID         int64
	offlineExpiry        time.Time
	offlineHandle        string
	offlineTargetAgentID int64
	inviterSessionID     *int64
	redirects            []domain.SessionRedirect
	historyNote          string
	historyCode          domain.InviteWarningCode
}

func (s *Service) inviteParticipantInTx(ctx context.Context, actor domain.Actor, in InviteParticipantInput, now time.Time) (inviteTxResult, error) {
	var result inviteTxResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.lockThreadEntries(txCtx, in.ThreadID); err != nil {
			return err
		}
		th, err := s.loadThreadForParticipantChange(txCtx, actor, in.ThreadID)
		if err != nil {
			return err
		}
		if th.State == domain.ThreadStateArchived {
			return domain.Conflict(
				apiv3.CodeThreadArchived,
				"Archived threads cannot accept new participants.",
				"Open a new thread instead.",
			)
		}
		inviter, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}
		result.inviterSessionID = inviter.sessionID
		target, err := s.resolveInviteTarget(txCtx, actor, in, th)
		if err != nil {
			return err
		}
		if err := s.refuseOtherSessionOfCrew(txCtx, actor, in.AgentRef, th, target); err != nil {
			return err
		}
		if target.redirect != nil {
			result.redirects = []domain.SessionRedirect{*target.redirect}
		}
		if err := s.observeTowards(txCtx, domain.AskGesture(domain.StructureGestureEnterThread, th.ID, actor), target); err != nil {
			return err
		}
		handled, err := s.resolveInviteAdmission(txCtx, th, actor, inviter, target, in, now, &result)
		if err != nil {
			return err
		}
		if handled {
			return nil
		}
		reading, err := s.invitedReading(txCtx, actor, th, target, in.History)
		if err != nil {
			return err
		}
		result.historyNote = reading.note
		result.historyCode = reading.warningCode
		handled, err = s.tryCreateOfflineInvite(txCtx, actor, th, target, inviter, reading, in, now, &result)
		if err != nil {
			return err
		}
		if handled {
			return nil
		}
		return s.finalizeDirectInvite(txCtx, th, target, inviter, reading.from, in.Reason, now, &result)
	})
	if err != nil {
		return inviteTxResult{}, err
	}
	return result, nil
}

func (s *Service) resolveInviteTarget(txCtx context.Context, actor domain.Actor, in InviteParticipantInput, th domain.Thread) (resolvedTarget, error) {
	target, err := s.resolveTargetInScope(txCtx, actor, in.AgentRef, th.ID, th.TeamID)
	if err == nil {
		return target, nil
	}
	// An open team thread may name a teammate's private agent, pending the owner's
	// approval, without revealing agents outside the team.
	if th.Scope == domain.ThreadScopeTeam && th.State == domain.ThreadStateOpen && th.TeamID != nil && *th.TeamID > 0 {
		var refusal *domain.Refusal
		if errors.As(err, &refusal) && refusal.Code == apiv3.CodeUnknownAgent {
			if parsed, ref := domain.ParseAgentTarget(in.AgentRef); ref == nil && parsed.SessionCode == "" {
				tmAgent, tmMach, tmErr := s.stores.AgentResolution.ResolveTeamMemberAgentByHandle(txCtx, *th.TeamID, parsed.AgentName, parsed.MachineName)
				if tmErr != nil && !errors.Is(tmErr, domain.ErrNotFound) {
					return resolvedTarget{}, tmErr
				}
				if tmErr == nil {
					var resolvedOwnerID int64
					if tmAgent.UserID != nil {
						resolvedOwnerID = *tmAgent.UserID
					}
					return resolvedTarget{
						agentID:     tmAgent.ID,
						machineID:   tmAgent.MachineID,
						ownerUserID: resolvedOwnerID,
						agentName:   tmAgent.Name,
						agentType:   tmAgent.AgentType,
						handle:      tmAgent.Name + "@" + tmMach,
					}, nil
				}
			}
		}
	}
	return resolvedTarget{}, err
}

func (s *Service) resolveInviteAdmission(txCtx context.Context, th domain.Thread, actor domain.Actor, inviter resolvedActorIdentity, target resolvedTarget, in InviteParticipantInput, now time.Time, result *inviteTxResult) (bool, error) {
	entrant := domain.OwnerThreadEntrant{AccountID: target.ownerUserID, IsPerson: isHumanAgentType(target.agentType)}
	if refusal := domain.RefuseOutsideInOwnerThread(th.ReservedTo, entrant); refusal != nil {
		return false, refusal
	}
	admitErr := s.verifyParticipantAdmission(txCtx, th.ID, th.Scope, th.OwnerUserID, th.TeamID, target)
	if admitErr == nil {
		return false, nil
	}
	admitted, err := s.tryGrantTeamOperatorInviteAdmission(txCtx, th, actor, target, now)
	if err != nil {
		return false, err
	}
	if admitted {
		return false, nil
	}
	handled, err := s.tryQueueTeamPendingInvite(txCtx, th, inviter, target, in, now, result)
	if err != nil {
		return false, err
	}
	if handled {
		return true, nil
	}
	return false, admitErr
}

func (s *Service) tryGrantTeamOperatorInviteAdmission(txCtx context.Context, th domain.Thread, actor domain.Actor, target resolvedTarget, now time.Time) (bool, error) {
	// An operator adding their own agent to a team thread is admitted at once, instead of failing or
	// queuing a self-approval invite, even if the session holds an availability in another team.
	if th.Scope != domain.ThreadScopeTeam ||
		th.TeamID == nil || *th.TeamID <= 0 ||
		isHumanAgentType(target.agentType) ||
		actor.Kind != domain.ActorOperator ||
		actor.UserID <= 0 ||
		target.ownerUserID != actor.UserID {
		return false, nil
	}
	isMember, memErr := s.stores.TeamMembership.IsTeamMember(txCtx, *th.TeamID, actor.UserID)
	if memErr != nil {
		return false, memErr
	}
	if !domain.CanPerformThreadAction(domain.ThreadActionManageParticipants, domain.ThreadActionRelation{
		TeamThread: true,
		TeamMember: isMember,
	}) {
		return false, nil
	}
	if err := s.stores.ThreadGrants.GrantThreadAgent(txCtx, th.ID, target.agentID, actor.UserID, now); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) tryQueueTeamPendingInvite(txCtx context.Context, th domain.Thread, inviter resolvedActorIdentity, target resolvedTarget, in InviteParticipantInput, now time.Time, result *inviteTxResult) (bool, error) {
	if th.Scope != domain.ThreadScopeTeam ||
		th.State != domain.ThreadStateOpen ||
		th.TeamID == nil || *th.TeamID <= 0 ||
		isHumanAgentType(target.agentType) ||
		target.ownerUserID <= 0 {
		return false, nil
	}
	isOwnerMember, memErr := s.stores.TeamMembership.IsTeamMember(txCtx, *th.TeamID, target.ownerUserID)
	if memErr != nil {
		return false, memErr
	}
	if !isOwnerMember {
		return false, nil
	}
	reqAgentID := inviter.agentID
	inv, created, invErr := s.stores.PendingInvites.CreateOrReusePendingAgentInvite(txCtx, domain.PendingAgentInvite{
		ThreadID:           th.ID,
		TeamID:             *th.TeamID,
		TargetAgentID:      target.agentID,
		TargetSessionID:    target.sessionID,
		OwnerUserID:        target.ownerUserID,
		RequesterAgentID:   &reqAgentID,
		RequesterSessionID: inviter.sessionID,
		RequesterHandle:    inviter.handle,
		Reason:             strings.TrimSpace(in.Reason),
		State:              domain.PendingInviteStatePending,
		CreatedAt:          now,
	})
	if invErr != nil {
		return false, invErr
	}
	if created {
		pendingEvent, evPayload, evErr := domain.EncodeEventFields(domain.InvitePendingEvent{
			AgentID:         inv.TargetAgentID,
			AgentName:       inv.TargetAgentName,
			InviteID:        inv.ID,
			OwnerName:       inv.OwnerName,
			OwnerUserID:     inv.OwnerUserID,
			RequesterHandle: inv.RequesterHandle,
			TeamName:        inv.TeamName,
		})
		if evErr != nil {
			return false, evErr
		}
		sysMsg, msgErr := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:        th.ID,
			OwnerUserID:     th.OwnerUserID,
			TeamID:          th.TeamID,
			Kind:            domain.MessageKindSystem,
			CausedByAgent:   &inviter.agentID,
			CausedBySession: inviter.sessionID,
			Content:         fmt.Sprintf("Pending approval from %s: %s invited by %s.", inv.OwnerName, inv.TargetAgentName, inv.RequesterHandle),
			Event:           pendingEvent,
			EventData:       evPayload,
			CreatedAt:       now,
		})
		if msgErr != nil {
			return false, msgErr
		}
		if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
			return false, err
		}
		th.LastMessageID = &sysMsg.ID
		th.LastActivityAt = now
	}
	allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
	if err != nil {
		return false, err
	}
	result.thread = th
	result.parts = allParts
	result.pendingInvite = &inv
	result.pendingNew = created
	result.notifyMach, result.notifyUsers = collectAudience(th, allParts)
	result.notifyUsers = appendUniqueInt64(result.notifyUsers, inv.OwnerUserID)
	return true, nil
}

func (s *Service) tryCreateOfflineInvite(txCtx context.Context, actor domain.Actor, th domain.Thread, target resolvedTarget, inviter resolvedActorIdentity, reading invitedReading, in InviteParticipantInput, now time.Time, result *inviteTxResult) (bool, error) {
	// An agent without any live session cannot join yet: record a pending
	// invitation that its next declared session will accept.
	if isHumanAgentType(target.agentType) || target.sessionID != nil {
		return false, nil
	}
	live, liveErr := s.stores.OfflineInvitations.AgentHasLiveSession(txCtx, target.agentID)
	if liveErr != nil {
		return false, liveErr
	}
	if live {
		return false, nil
	}
	kind := "agent"
	if actor.Kind == domain.ActorOperator {
		kind = "operator"
	}
	expires := now.Add(offlineInvitationTTL)
	waiting, cErr := s.stores.OfflineInvitations.CreateOfflineInvitation(txCtx, messagingports.OfflineInvitationInput{
		ThreadID:        th.ID,
		AgentID:         target.agentID,
		InvitedBy:       &inviter.agentID,
		InvitedByKind:   kind,
		InvitedByLabel:  domain.TruncateRunes(inviter.handle, 200),
		IncludeHistory:  in.History,
		ReadsFrom:       reading.from,
		CreatedAt:       now,
		ExpiresAt:       expires,
		ReplacesWaiting: reading.replacesWaiting,
		AgreementID:     shared.AgreementOf(txCtx),
	})
	if cErr != nil {
		return false, cErr
	}
	if waiting.ReadsFrom == 0 {
		result.historyNote = ""
		result.historyCode = ""
	}
	if waiting.IsCreated {
		// The sessions the line speaks of: the role it reads is that of the one who
		// invites, and of the one that enters when it already has a session (#943).
		invitedEvent, evPayload, evErr := domain.EncodeEventFields(domain.InvitedEvent{
			Actor:       domain.AgentEventActor(inviter.handle),
			AgentID:     target.agentID,
			ByAgentID:   inviter.agentID,
			BySessionID: lineSessionID(inviter.sessionID),
			Cause:       domain.InviteCauseRequested,
			Invitee:     target.handle,
			Pending:     domain.InvitePendingStatePending,
			Reason:      strings.TrimSpace(in.Reason),
			SessionID:   lineSessionID(target.sessionID),
		})
		if evErr != nil {
			return false, evErr
		}
		sysMsg, msgErr := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:        th.ID,
			OwnerUserID:     th.OwnerUserID,
			TeamID:          th.TeamID,
			Kind:            domain.MessageKindSystem,
			CausedByAgent:   &inviter.agentID,
			CausedBySession: inviter.sessionID,
			Content:         fmt.Sprintf("%s invited %s: waiting for its next session%s.", inviter.handle, target.handle, entryReasonTail(in.Reason)),
			Event:           invitedEvent,
			EventData:       evPayload,
			CreatedAt:       now,
		})
		if msgErr != nil {
			return false, msgErr
		}
		if err := s.stores.OfflineInvitations.SetOfflineInvitationMessage(txCtx, waiting.ID, sysMsg.ID); err != nil {
			return false, err
		}
		if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
			return false, err
		}
		th.LastMessageID = &sysMsg.ID
		th.LastActivityAt = now
	}
	allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
	if err != nil {
		return false, err
	}
	result.thread = th
	result.parts = allParts
	result.offlineInvID = waiting.ID
	result.offlineExpiry = expires
	result.offlineHandle = target.handle
	result.offlineTargetAgentID = target.agentID
	return true, nil
}

func (s *Service) finalizeDirectInvite(txCtx context.Context, th domain.Thread, target resolvedTarget, inviter resolvedActorIdentity, readsFrom int64, reason string, now time.Time, result *inviteTxResult) error {
	p, wasAdded, updatedThread, err := s.addInviteParticipant(txCtx, th, target, inviter, readsFrom, reason, now)
	if err != nil {
		return err
	}
	allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
	if err != nil {
		return err
	}
	result.thread = updatedThread
	result.participant = p
	result.added = wasAdded
	result.parts = allParts
	result.notifyMach, result.notifyUsers = collectAudience(updatedThread, allParts)
	return nil
}

func (s *Service) addInviteParticipant(txCtx context.Context, th domain.Thread, target resolvedTarget, inviter resolvedActorIdentity, readsFrom int64, reason string, now time.Time) (domain.ThreadParticipant, bool, domain.Thread, error) {
	alreadyParticipant := false
	if target.sessionID != nil && *target.sessionID > 0 {
		_, already, err := s.stores.ParticipantReads.FindParticipant(txCtx, th.ID, target.agentID, target.sessionID)
		if err != nil {
			return domain.ThreadParticipant{}, false, th, err
		}
		alreadyParticipant = already
	}
	p, wasAdded, err := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
		ThreadID:  th.ID,
		AgentID:   target.agentID,
		SessionID: target.sessionID,
		Role:      string(domain.ParticipantRoleMember),
		JoinedAt:  now,
		AddedBy:   &inviter.agentID,
		ReadsFrom: readsFrom,
	})
	if err != nil {
		return domain.ThreadParticipant{}, false, th, err
	}
	if wasAdded {
		if target.sessionID != nil && domain.ShouldAdvanceEntryReceipt(*target.sessionID, wasAdded, alreadyParticipant) {
			if err := s.seedSessionEntryThreadReceipt(txCtx, *target.sessionID, th.ID, now); err != nil {
				return domain.ThreadParticipant{}, false, th, err
			}
		}
		inviteRef := target.displayRef()
		// The sessions the line speaks of: the one that enters and the one that
		// brings it in, so each side reads its own role (#943).
		invitedEvent, evPayload, err := domain.EncodeEventFields(domain.InvitedEvent{
			Actor:       domain.AgentEventActor(inviter.handle),
			AgentID:     target.agentID,
			ByAgentID:   inviter.agentID,
			BySessionID: lineSessionID(inviter.sessionID),
			Cause:       domain.InviteCauseRequested,
			Invitee:     inviteRef,
			Reason:      reason,
			SessionID:   lineSessionID(target.sessionID),
		})
		if err != nil {
			return domain.ThreadParticipant{}, false, th, err
		}
		sysMsg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:        th.ID,
			OwnerUserID:     th.OwnerUserID,
			TeamID:          th.TeamID,
			Kind:            domain.MessageKindSystem,
			CausedByAgent:   &inviter.agentID,
			CausedBySession: inviter.sessionID,
			Content:         fmt.Sprintf("%s invited by %s%s.", inviteRef, inviter.handle, entryReasonNote(reason)),
			Event:           invitedEvent,
			EventData:       evPayload,
			CreatedAt:       now,
		})
		if err != nil {
			return domain.ThreadParticipant{}, false, th, err
		}
		if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
			return domain.ThreadParticipant{}, false, th, err
		}
		th.LastMessageID = &sysMsg.ID
		th.LastActivityAt = now
		line := domain.InvitationBreadcrumbLine(th.Subject, th.ID, reason)
		if _, err := s.stores.Conduct.CreateBreadcrumb(txCtx, domain.Breadcrumb{
			ToAgent:   target.agentID,
			ThreadID:  &th.ID,
			Kind:      domain.BreadcrumbKindInvitation,
			Line:      line,
			FromAgent: &inviter.agentID,
			CreatedAt: now,
			ToSession: target.sessionID,
		}); err != nil {
			return domain.ThreadParticipant{}, false, th, err
		}
	}
	return p, wasAdded, th, nil
}

func (s *Service) inviteParticipantResult(ctx context.Context, actor domain.Actor, in InviteParticipantInput, result inviteTxResult, now time.Time) (InviteParticipantResult, error) {
	if result.pendingInvite != nil {
		if result.pendingNew {
			s.publishThreadEvent(ctx, result.thread, result.notifyMach, result.notifyUsers, domain.LivePendingAgentInvite{
				InviteID:      result.pendingInvite.ID,
				OwnerUserID:   result.pendingInvite.OwnerUserID,
				TargetAgentID: result.pendingInvite.TargetAgentID,
				TeamID:        result.pendingInvite.TeamID,
				ThreadID:      result.thread.ID,
			}, now)
		}
		return InviteParticipantResult{
			Pending:       true,
			PendingInvite: result.pendingInvite,
		}, nil
	}
	if result.offlineInvID > 0 {
		detail, err := s.buildThreadDetail(ctx, result.thread, result.parts)
		if err != nil {
			return InviteParticipantResult{}, err
		}
		codes, warning := result.withHistoryWarning(domain.InviteWarningWaitingForSession,
			fmt.Sprintf("%s has no open session: the invitation is waiting for its next session, which will join the thread (expires %s).",
				result.offlineHandle, result.offlineExpiry.UTC().Format("2006-01-02 15:04")))
		return InviteParticipantResult{
			Thread:               detail,
			Offline:              true,
			OfflineInvitationID:  result.offlineInvID,
			OfflineExpiresAt:     result.offlineExpiry,
			OfflineTargetAgentID: result.offlineTargetAgentID,
			OfflineTargetHandle:  result.offlineHandle,
			Warning:              warning,
			WarningCodes:         codes,
		}, nil
	}
	if result.added {
		s.publishThreadEvent(ctx, result.thread, result.notifyMach, result.notifyUsers, domain.LiveParticipantAdded{
			ThreadID: result.thread.ID, AgentID: result.participant.AgentID,
		}, now)
		s.wakeHibernatedForOpenThread(ctx, result.thread, result.inviterSessionID, "participant_added", result.participant.AgentID)
	}
	var zdrCode domain.InviteWarningCode
	warning := ""
	if result.added {
		zdrCode, warning = s.inviteThreadWarning(ctx, actor, result.thread, result.participant, in.History && result.historyNote == "")
	}
	codes, combinedWarning := result.withHistoryWarning(zdrCode, warning)
	detail, err := s.buildThreadDetail(ctx, result.thread, result.parts)
	if err != nil {
		return InviteParticipantResult{}, err
	}
	detail.SessionRedirects = result.redirects
	return InviteParticipantResult{
		Participant:  result.participant,
		Added:        result.added,
		Thread:       detail,
		Warning:      combinedWarning,
		WarningCodes: codes,
	}, nil
}
