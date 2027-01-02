package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) makeEntry(ctx context.Context, actor domain.Actor, input threadEntryInput) (InviteParticipantResult, error) {
	threadID := input.ThreadID
	reason, err := joinEntryReason(actor, threadID, input.Reason)
	if err != nil {
		return InviteParticipantResult{}, err
	}
	now := s.clock.Now().UTC()
	var (
		thread      domain.Thread
		participant domain.ThreadParticipant
		added       bool
		sysMsgID    int64
		notifyMach  []int64
		notifyUsers []int64
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		loadedThread, present, joiner, err := s.prepareJoinThread(txCtx, actor, threadID, now)
		if err != nil {
			return err
		}
		supersededPart, superseded, err := s.supersededThreadParticipant(txCtx, actor, loadedThread.ID, present)
		if err != nil {
			return err
		}
		if superseded {
			thread = loadedThread
			participant = supersededPart
			return nil
		}
		if present == nil {
			if err := s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureEnterThread, loadedThread.ID, actor)); err != nil {
				return err
			}
		}
		// Keep reads_from = 0 for history; seed receipt before sysMsg (#2374).
		joinedPart, wasAdded, joinMsgID, err := s.addJoinThreadParticipant(txCtx, loadedThread, joiner, actor, reason, present, now)
		if err != nil {
			return err
		}
		sysMsgID = joinMsgID
		thread = loadedThread
		participant = joinedPart
		added = wasAdded
		notifyMach, notifyUsers, err = s.joinNotificationAudience(txCtx, loadedThread, wasAdded)
		return err
	})
	if err != nil {
		return InviteParticipantResult{}, err
	}
	if added {
		s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveParticipantAdded{
			ThreadID: thread.ID, AgentID: participant.AgentID, SystemMessageID: &sysMsgID,
		}, now)
		if sysMsgID > 0 {
			s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveMessageCreated{
				ThreadID: thread.ID, MessageID: sysMsgID, Kind: string(domain.MessageKindSystem),
			}, now)
		}
	}
	return InviteParticipantResult{
		Participant: participant,
		Added:       added,
	}, nil
}

func (s *Service) prepareJoinThread(txCtx context.Context, actor domain.Actor, threadID int64, now time.Time) (domain.Thread, *domain.ThreadParticipant, resolvedActorIdentity, error) {
	if err := s.lockThreadEntries(txCtx, threadID); err != nil {
		return domain.Thread{}, nil, resolvedActorIdentity{}, err
	}
	loadedThread, present, err := s.loadAuthorizedThreadWithJoin(txCtx, actor, threadID, false, true)
	if err != nil {
		return domain.Thread{}, nil, resolvedActorIdentity{}, err
	}
	if loadedThread.State == domain.ThreadStateArchived {
		return domain.Thread{}, nil, resolvedActorIdentity{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Archived threads cannot accept new participants.",
			"Open a new thread instead.",
		)
	}
	joiner, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return domain.Thread{}, nil, resolvedActorIdentity{}, err
	}
	if err := s.checkJoinAdmission(txCtx, actor, loadedThread, joiner); err != nil {
		return domain.Thread{}, nil, resolvedActorIdentity{}, err
	}
	return loadedThread, present, joiner, nil
}

func (s *Service) joinNotificationAudience(txCtx context.Context, thread domain.Thread, wasAdded bool) ([]int64, []int64, error) {
	if !wasAdded {
		return nil, nil, nil
	}
	allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, thread.ID)
	if err != nil {
		return nil, nil, err
	}
	notifyMach, notifyUsers := collectAudience(thread, allParts)
	return notifyMach, notifyUsers, nil
}

func (s *Service) supersededThreadParticipant(txCtx context.Context, actor domain.Actor, threadID int64, present *domain.ThreadParticipant) (domain.ThreadParticipant, bool, error) {
	if present != nil || actor.Kind != domain.ActorSession || actor.SessionID <= 0 || s.stores.AgentResolution == nil {
		return domain.ThreadParticipant{}, false, nil
	}
	chain, err := domain.CollectHandoffSuccessorChain(actor.SessionID, func(sessionID int64) (domain.SessionDetail, bool, error) {
		return s.stores.AgentResolution.ResolveHandoffSuccessor(txCtx, actor.UserID, sessionID)
	})
	if err != nil || len(chain) == 0 {
		return domain.ThreadParticipant{}, false, err
	}
	participants, err := s.stores.ParticipantReads.ListParticipants(txCtx, threadID)
	if err != nil {
		return domain.ThreadParticipant{}, false, err
	}
	foundPart, found := domain.FindSupersededThreadParticipant(actor.SessionID, chain, participants)
	return foundPart, found, nil
}

func (s *Service) checkJoinAdmission(txCtx context.Context, actor domain.Actor, thread domain.Thread, joiner resolvedActorIdentity) error {
	if actor.Kind != domain.ActorSession {
		return nil
	}
	if refusal := domain.RefuseOutsideInOwnerThread(thread.ReservedTo, domain.OwnerThreadEntrant{AccountID: actor.UserID}); refusal != nil {
		return refusal
	}
	return s.verifyParticipantAdmission(txCtx, thread.ID, thread.Scope, thread.OwnerUserID, thread.TeamID, resolvedTarget{
		agentID:     joiner.agentID,
		sessionID:   joiner.sessionID,
		ownerUserID: actor.UserID,
	})
}

func (s *Service) addJoinThreadParticipant(txCtx context.Context, th domain.Thread, me resolvedActorIdentity, actor domain.Actor, reason string, present *domain.ThreadParticipant, now time.Time) (domain.ThreadParticipant, bool, int64, error) {
	readsFrom, err := s.joinedReadsFrom(txCtx, actor, th.ID, present)
	if err != nil {
		return domain.ThreadParticipant{}, false, 0, err
	}
	p, wasAdded, err := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
		ThreadID:  th.ID,
		AgentID:   me.agentID,
		SessionID: me.sessionID,
		Role:      string(domain.ParticipantRoleMember),
		JoinedAt:  now,
		AddedBy:   &me.agentID,
		ReadsFrom: readsFrom,
	})
	if err != nil {
		return domain.ThreadParticipant{}, false, 0, err
	}
	if !wasAdded {
		return p, false, 0, nil
	}
	if actor.Kind == domain.ActorSession && domain.ShouldAdvanceEntryReceipt(actor.SessionID, wasAdded, present != nil) {
		if err := s.seedSessionEntryThreadReceipt(txCtx, actor.SessionID, th.ID, now); err != nil {
			return domain.ThreadParticipant{}, false, 0, err
		}
	}
	msgID, err := s.postJoinThreadMessage(txCtx, th, me, actor, reason, now)
	if err != nil {
		return domain.ThreadParticipant{}, false, 0, err
	}
	return p, true, msgID, nil
}

func (s *Service) postJoinThreadMessage(txCtx context.Context, th domain.Thread, me resolvedActorIdentity, actor domain.Actor, reason string, now time.Time) (int64, error) {
	// The line names the handle, never a role: the foreign-viewer mask keys on the handle (#877).
	// The role it reads is this session's, never another session's of the same agent (#943).
	ev := domain.JoinedEvent{
		Actor:       domain.EventActorOf(actor, me.handle),
		AgentID:     me.agentID,
		Cause:       domain.JoinCauseRequested,
		Participant: me.handle,
		Reason:      reason,
	}
	if me.sessionID != nil && *me.sessionID > 0 {
		ev.SessionID = *me.sessionID
	}
	event, evData, err := domain.EncodeEventFields(ev)
	if err != nil {
		return 0, err
	}
	sysMsg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &me.agentID,
		CausedBySession: me.sessionID,
		Content:         fmt.Sprintf("%s came on its own%s.", me.handle, entryReasonNote(reason)),
		Event:           event,
		EventData:       evData,
		CreatedAt:       now,
	})
	if err != nil {
		return 0, err
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
		return 0, err
	}
	return sysMsg.ID, nil
}

func (s *Service) seedSessionEntryThreadReceipt(txCtx context.Context, sessionID, threadID int64, now time.Time) error {
	if sessionID <= 0 {
		return nil
	}
	maxMsgID, err := s.stores.ParticipantReads.GetThreadMaxMessageID(txCtx, threadID)
	if err != nil {
		return err
	}
	return s.stores.Receipts.SeedThreadReceipt(txCtx, domain.ThreadReceipt{
		SessionID:    sessionID,
		ThreadID:     threadID,
		ReceivedUpto: maxMsgID,
		ReceivedAt:   now,
		Mode:         "push",
	})
}

func (s *Service) DecidePendingInvite(ctx context.Context, actor domain.Actor, in DecidePendingInviteInput) (DecidePendingInviteResult, error) {
	action, direction, err := validateDecidePendingInvite(actor, in)
	if err != nil {
		return DecidePendingInviteResult{}, err
	}
	now := s.clock.Now().UTC()
	var (
		thread      domain.Thread
		result      DecidePendingInviteResult
		notifyMach  []int64
		notifyUsers []int64
		eventType   domain.LiveEventType
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		inv, th, decider, err := s.loadPendingInviteDecision(txCtx, actor, in, now)
		if err != nil {
			return err
		}
		decision, err := s.applyPendingInviteDecision(txCtx, actor, inv, th, decider, action, direction, now)
		if err != nil {
			return err
		}
		result.Participant = decision.participant
		sysMsg, err := s.finalizePendingInviteDecision(txCtx, actor, inv, th, decider, action, decision, now)
		if err != nil {
			return err
		}
		eventType = decision.eventType
		allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		inv.State = decision.newState
		inv.DecidedAt = &now
		decBy := actor.UserID
		inv.DecidedBy = &decBy
		result.Invite = inv
		result.Action = action
		result.Direction = direction
		result.SystemMessage = &sysMsg
		thread = th
		notifyMach, notifyUsers = collectAudience(th, allParts)
		notifyUsers = appendUniqueInt64(notifyUsers, inv.OwnerUserID)
		if inv.TargetMachineID > 0 {
			notifyMach = appendUniqueInt64(notifyMach, inv.TargetMachineID)
		}
		return nil
	})
	if err != nil {
		return DecidePendingInviteResult{}, err
	}
	s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, inviteDecisionEvent(eventType, result, thread.ID, action), now)
	return result, nil
}

func validateDecidePendingInvite(actor domain.Actor, in DecidePendingInviteInput) (string, string, error) {
	if !actor.IsAuthenticated() {
		return "", "", domain.ErrUnauthorized
	}
	if actor.Kind != domain.ActorOperator || actor.UserID <= 0 {
		return "", "", domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only the human owner of the agent can decide a pending invitation.",
			"Sign in to the web interface as the agent owner to approve or refuse.",
		)
	}
	action := strings.TrimSpace(in.Action)
	if action != "thread_only" && action != "lend_team" && action != "refuse" {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Unsupported invite decision action %q.", action),
			"Use one of: thread_only, lend_team, refuse.",
		)
	}
	direction := strings.TrimSpace(in.Direction)
	if direction == "" {
		direction = "listen"
	}
	if direction != "listen" && direction != "open" && direction != "both" {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Unsupported availability direction %q.", direction),
			"Use one of: listen, open, both.",
		)
	}
	return action, direction, nil
}

func (s *Service) loadPendingInviteDecision(txCtx context.Context, actor domain.Actor, in DecidePendingInviteInput, now time.Time) (domain.PendingAgentInvite, domain.Thread, resolvedActorIdentity, error) {
	inv, err := s.stores.PendingInvites.GetPendingAgentInvite(txCtx, in.InviteID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.PendingAgentInvite{}, domain.Thread{}, resolvedActorIdentity{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Pending invitation %d was not found.", in.InviteID),
				"Verify the invitation ID and retry.",
			)
		}
		return domain.PendingAgentInvite{}, domain.Thread{}, resolvedActorIdentity{}, err
	}
	if inv.OwnerUserID != actor.UserID {
		return domain.PendingAgentInvite{}, domain.Thread{}, resolvedActorIdentity{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Only the owner of the invited agent can decide this request.",
			"Ask the agent owner to approve or refuse the invitation.",
		)
	}
	if inv.State != domain.PendingInviteStatePending {
		return domain.PendingAgentInvite{}, domain.Thread{}, resolvedActorIdentity{}, domain.Conflict(
			apiv3.CodeInvalidField,
			"This invitation has already been decided.",
			"Reload the thread or your pending requests.",
		)
	}
	th, err := s.stores.ThreadQueries.GetThread(txCtx, inv.ThreadID)
	if err != nil {
		return domain.PendingAgentInvite{}, domain.Thread{}, resolvedActorIdentity{}, err
	}
	decider, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return domain.PendingAgentInvite{}, domain.Thread{}, resolvedActorIdentity{}, err
	}
	return inv, th, decider, nil
}

type pendingInviteDecision struct {
	newState    domain.PendingInviteState
	sysContent  string
	sysEvent    string
	evData      []byte
	eventType   domain.LiveEventType
	participant *domain.ThreadParticipant
}

func (s *Service) applyPendingInviteDecision(txCtx context.Context, actor domain.Actor, inv domain.PendingAgentInvite, th domain.Thread, decider resolvedActorIdentity, action, direction string, now time.Time) (pendingInviteDecision, error) {
	switch action {
	case "thread_only":
		if th.State != domain.ThreadStateOpen {
			return pendingInviteDecision{}, domain.Conflict(
				apiv3.CodeThreadClosed,
				"Cannot approve a thread-only grant on a closed or archived thread.",
				"Reopen the thread first or refuse the invitation.",
			)
		}
		if err := s.stores.ThreadGrants.GrantThreadAgent(txCtx, th.ID, inv.TargetAgentID, actor.UserID, now); err != nil {
			return pendingInviteDecision{}, err
		}
		sysEvent, approvalData, err := domain.EncodeEventFields(domain.InviteApprovedEvent{
			Action:      domain.InviteApprovalThreadOnly,
			AgentID:     inv.TargetAgentID,
			AgentName:   inv.TargetAgentName,
			InviteID:    inv.ID,
			OwnerName:   inv.OwnerName,
			OwnerUserID: inv.OwnerUserID,
			Reason:      strings.TrimSpace(inv.Reason),
		})
		if err != nil {
			return pendingInviteDecision{}, err
		}
		return s.addInviteDecisionParticipant(txCtx, th, inv, decider, now, domain.PendingInviteStateApprovedThread, sysEvent,
			fmt.Sprintf("%s approved for this thread by %s%s.", inv.TargetAgentName, inv.OwnerName, entryReasonTail(inv.Reason)),
			approvalData, domain.LiveTypeParticipantAdded)
	case "lend_team":
		if err := s.stores.Availability.UpsertTeamAvailability(txCtx, inv.TargetAgentID, inv.TeamID, direction, actor.UserID, inv.TargetSessionID, now); err != nil {
			return pendingInviteDecision{}, err
		}
		sysEvent, lendData, err := domain.EncodeEventFields(domain.InviteApprovedEvent{
			Action:      domain.InviteApprovalLendTeam,
			AgentID:     inv.TargetAgentID,
			AgentName:   inv.TargetAgentName,
			Direction:   direction,
			InviteID:    inv.ID,
			OwnerName:   inv.OwnerName,
			OwnerUserID: inv.OwnerUserID,
			Reason:      strings.TrimSpace(inv.Reason),
			TeamName:    inv.TeamName,
		})
		if err != nil {
			return pendingInviteDecision{}, err
		}
		decision := pendingInviteDecision{
			newState:   domain.PendingInviteStateApprovedTeam,
			sysEvent:   sysEvent,
			sysContent: fmt.Sprintf("%s lent to %s and joined the thread%s.", inv.TargetAgentName, inv.TeamName, entryReasonTail(inv.Reason)),
			evData:     lendData,
			eventType:  domain.LiveTypeParticipantAdded,
		}
		if th.State == domain.ThreadStateOpen {
			p, err := s.addInviteeParticipant(txCtx, th, inv, decider, now)
			if err != nil {
				return pendingInviteDecision{}, err
			}
			decision.participant = &p
		}
		return decision, nil
	default:
		sysEvent, refuseData, err := domain.EncodeEventFields(domain.InviteRefusedEvent{
			Action:          "refuse",
			AgentID:         inv.TargetAgentID,
			AgentName:       inv.TargetAgentName,
			InviteID:        inv.ID,
			OwnerName:       inv.OwnerName,
			OwnerUserID:     inv.OwnerUserID,
			RequesterHandle: inv.RequesterHandle,
		})
		if err != nil {
			return pendingInviteDecision{}, err
		}
		return pendingInviteDecision{
			newState:   domain.PendingInviteStateRefused,
			sysEvent:   sysEvent,
			sysContent: fmt.Sprintf("Invitation of %s refused by %s.", inv.TargetAgentName, inv.OwnerName),
			evData:     refuseData,
			eventType:  domain.LiveTypePendingAgentInviteDecided,
		}, nil
	}
}

func inviteDecisionEvent(eventType domain.LiveEventType, result DecidePendingInviteResult, threadID int64, action string) domain.LiveEvent {
	decided := domain.LivePendingAgentInviteDecided{
		Action:        action,
		InviteID:      result.Invite.ID,
		OwnerUserID:   result.Invite.OwnerUserID,
		TargetAgentID: result.Invite.TargetAgentID,
		ThreadID:      threadID,
	}
	if eventType != domain.LiveTypeParticipantAdded {
		return decided
	}
	return domain.LiveParticipantAdded{
		Action:        decided.Action,
		InviteID:      decided.InviteID,
		OwnerUserID:   decided.OwnerUserID,
		TargetAgentID: decided.TargetAgentID,
		ThreadID:      decided.ThreadID,
	}
}

func (s *Service) addInviteDecisionParticipant(txCtx context.Context, th domain.Thread, inv domain.PendingAgentInvite, decider resolvedActorIdentity, now time.Time, newState domain.PendingInviteState, sysEvent, sysContent string, evData []byte, eventType domain.LiveEventType) (pendingInviteDecision, error) {
	p, err := s.addInviteeParticipant(txCtx, th, inv, decider, now)
	if err != nil {
		return pendingInviteDecision{}, err
	}
	return pendingInviteDecision{
		newState:    newState,
		sysContent:  sysContent,
		sysEvent:    sysEvent,
		evData:      evData,
		eventType:   eventType,
		participant: &p,
	}, nil
}

func (s *Service) addInviteeParticipant(txCtx context.Context, th domain.Thread, inv domain.PendingAgentInvite, decider resolvedActorIdentity, now time.Time) (domain.ThreadParticipant, error) {
	if refusal := domain.RefuseOutsideInOwnerThread(th.ReservedTo, domain.OwnerThreadEntrant{AccountID: inv.OwnerUserID}); refusal != nil {
		return domain.ThreadParticipant{}, refusal
	}
	alreadyParticipant := false
	if inv.TargetSessionID != nil && *inv.TargetSessionID > 0 {
		_, already, err := s.stores.ParticipantReads.FindParticipant(txCtx, th.ID, inv.TargetAgentID, inv.TargetSessionID)
		if err != nil {
			return domain.ThreadParticipant{}, err
		}
		alreadyParticipant = already
	}
	p, wasAdded, err := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
		ThreadID:  th.ID,
		AgentID:   inv.TargetAgentID,
		SessionID: inv.TargetSessionID,
		Role:      string(domain.ParticipantRoleMember),
		JoinedAt:  now,
		AddedBy:   &decider.agentID,
		ReadsFrom: 0,
	})
	if err != nil {
		return domain.ThreadParticipant{}, err
	}
	if inv.TargetSessionID != nil && domain.ShouldAdvanceEntryReceipt(*inv.TargetSessionID, wasAdded, alreadyParticipant) {
		if err := s.seedSessionEntryThreadReceipt(txCtx, *inv.TargetSessionID, th.ID, now); err != nil {
			return domain.ThreadParticipant{}, err
		}
	}
	return p, nil
}

func (s *Service) finalizePendingInviteDecision(txCtx context.Context, actor domain.Actor, inv domain.PendingAgentInvite, th domain.Thread, decider resolvedActorIdentity, action string, decision pendingInviteDecision, now time.Time) (domain.Message, error) {
	updated, err := s.stores.PendingInvites.DecidePendingAgentInvite(txCtx, inv.ID, string(decision.newState), actor.UserID, now)
	if err != nil {
		return domain.Message{}, err
	}
	if !updated {
		return domain.Message{}, domain.Conflict(
			apiv3.CodeInvalidField,
			"This invitation has already been decided.",
			"Reload the thread or your pending requests.",
		)
	}
	evRaw := decision.evData
	sysMsg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &decider.agentID,
		CausedBySession: decider.sessionID,
		Content:         decision.sysContent,
		Event:           decision.sysEvent,
		EventData:       evRaw,
		CreatedAt:       now,
	})
	if err != nil {
		return domain.Message{}, err
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
		return domain.Message{}, err
	}
	if action == "thread_only" || action == "lend_team" {
		line := domain.ThreadRefLine("Approved for ", th.Subject, th.ID, "")
		if _, err := s.stores.Conduct.CreateBreadcrumb(txCtx, domain.Breadcrumb{
			ToAgent:   inv.TargetAgentID,
			ThreadID:  &th.ID,
			Kind:      domain.BreadcrumbKindInvitation,
			Line:      line,
			FromAgent: &decider.agentID,
			CreatedAt: now,
			ToSession: inv.TargetSessionID,
		}); err != nil {
			return domain.Message{}, err
		}
	}
	return sysMsg, nil
}
