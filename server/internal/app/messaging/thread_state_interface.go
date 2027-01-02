package messaging

import (
	"context"
	"errors"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

func (s *Service) loadThreadForStateChange(ctx context.Context, entry domain.ThreadStateEntry, actor domain.Actor, threadID int64, action domain.ThreadActionKind) (domain.Thread, error) {
	if entry == domain.ThreadStateFromInterface {
		if _, err := s.loadOperableThread(ctx, actor, threadID, action); err != nil {
			return domain.Thread{}, err
		}
		return s.loadThreadForAuthorization(ctx, threadID)
	}
	if action == domain.ThreadActionClose {
		return s.loadThreadForClose(ctx, actor, threadID)
	}
	thread, _, err := s.loadAuthorizedThread(ctx, actor, threadID, true)
	return thread, err
}

func (s *Service) loadOperableThread(ctx context.Context, actor domain.Actor, threadID int64, action domain.ThreadActionKind) (messagingports.VisibleThreadMeta, error) {
	visible, err := s.LoadVisibleThread(ctx, actor.UserID, threadID)
	if err != nil {
		return messagingports.VisibleThreadMeta{}, err
	}
	isMember := false
	if visible.Scope == domain.ThreadScopeTeam && visible.TeamID != nil && *visible.TeamID > 0 {
		isMember, err = s.stores.ThreadEntry.IsNonGuestTeamMember(ctx, *visible.TeamID, actor.UserID)
		if err != nil {
			return messagingports.VisibleThreadMeta{}, err
		}
	}
	owner := visible.OwnerUserID != nil && *visible.OwnerUserID == actor.UserID
	if !domain.CanPerformThreadAction(action, domain.VisibleThreadRelation(visible.Scope, visible.TeamVisibility, owner, isMember)) {
		return messagingports.VisibleThreadMeta{}, threadNotOperable(visible.ID)
	}
	return visible, nil
}

func (s *Service) CloseThreadFromInterface(ctx context.Context, actor domain.Actor, threadID int64, conclusion string, confirm bool) (domain.ThreadStateChange, []domain.PendingRequest, error) {
	input := CloseThreadInput{ThreadID: threadID, Conclusion: conclusion, Confirm: confirm}
	now := s.clock.Now().UTC()
	closed, _, notifyMach, notifyUsers, ownerID, err := s.closeThreadInTx(ctx, domain.ThreadStateFromInterface, actor, input, now)
	if err != nil {
		err = shared.TraceStoppedGesture(ctx, s.gestures, err)
		var ref *domain.Refusal
		if errors.As(err, &ref) && ref.Code == apiv3.CodePendingRequests {
			pending, listErr := s.listPendingRequests(ctx, threadID)
			if listErr != nil || len(pending) > 0 {
				return domain.ThreadStateChange{}, pending, listErr
			}
		}
		shared.RecordConductGuardrailBlock(ctx, s.conductRepo, s.logger, actor, threadID, ownerID, "close_thread", now, err)
		return domain.ThreadStateChange{}, nil, err
	}
	s.publishThreadEvent(ctx, closed, notifyMach, notifyUsers, domain.LiveThreadStateChanged{ThreadID: closed.ID, State: string(closed.State)}, now)
	return domain.ThreadStateChange{Thread: closed, At: now, SystemMessageID: lastMessageID(closed)}, nil, nil
}

func (s *Service) listPendingRequests(ctx context.Context, threadID int64) ([]domain.PendingRequest, error) {
	rows, err := s.stores.ThreadState.ListPendingRequestRecipients(ctx, threadID)
	if err != nil {
		return nil, err
	}
	var out []domain.PendingRequest
	index := make(map[int64]int, len(rows))
	for _, row := range rows {
		position, seen := index[row.RequestID]
		if !seen {
			position = len(out)
			index[row.RequestID] = position
			out = append(out, domain.PendingRequest{
				RequestID: row.RequestID,
				Excerpt:   row.Excerpt,
				CreatedAt: row.CreatedAt,
			})
		}
		recipient := row.Handle
		if row.SessionCode != "" {
			recipient += "#" + row.SessionCode
		}
		state := row.State
		if state == "" {
			state = apiv3.PendingRequestRecipientStatePending
		}
		out[position].Recipients = append(out[position].Recipients, recipient)
		out[position].RecipientDetails = append(out[position].RecipientDetails, domain.PendingRequestRecipient{
			Handle:      recipient,
			DisplayName: row.DisplayName,
			Role:        row.SessionRole,
			State:       state,
		})
	}
	return out, nil
}

func lastMessageID(thread domain.Thread) int64 {
	if thread.LastMessageID == nil {
		return 0
	}
	return *thread.LastMessageID
}

func (s *Service) ReopenThreadFromInterface(ctx context.Context, actor domain.Actor, threadID int64, reason string) (domain.ThreadStateChange, error) {
	input := ReopenThreadInput{ThreadID: threadID, Reason: reason}
	now := s.clock.Now().UTC()
	reopened, _, notifyMach, notifyUsers, err := s.reopenThreadInTx(ctx, domain.ThreadStateFromInterface, actor, input, now)
	if err != nil {
		return domain.ThreadStateChange{}, shared.TraceStoppedGesture(ctx, s.gestures, err)
	}
	s.publishThreadEvent(ctx, reopened, notifyMach, notifyUsers, domain.LiveThreadStateChanged{ThreadID: reopened.ID, State: string(reopened.State)}, now)
	return domain.ThreadStateChange{Thread: reopened, At: now, SystemMessageID: lastMessageID(reopened)}, nil
}

func (s *Service) RenameThreadFromInterface(ctx context.Context, actor domain.Actor, threadID int64, rawSubject string) (domain.ThreadRenameOutcome, error) {
	subject, ref := domain.ValidateThreadRename(rawSubject)
	if ref != nil {
		return domain.ThreadRenameOutcome{}, ref
	}
	visible, err := s.loadOperableThread(ctx, actor, threadID, domain.ThreadActionRename)
	if err != nil {
		return domain.ThreadRenameOutcome{}, err
	}
	if visible.State == domain.ThreadStateArchived {
		return domain.ThreadRenameOutcome{}, refuseArchivedRename()
	}
	res := domain.ThreadRenameOutcome{Subject: subject, Goal: visible.Goal, State: visible.State}
	if visible.Subject == subject {
		return res, nil
	}
	res.SystemMessageID, err = s.writeThreadRename(ctx, actor, threadRename{
		threadID: visible.ID, ownerUserID: visible.OwnerUserID, teamID: visible.TeamID, old: visible.Subject, subject: subject,
		content: "Thread renamed to " + quoted(subject) + " by operator.",
	})
	if err != nil {
		return domain.ThreadRenameOutcome{}, shared.TraceStoppedGesture(ctx, s.gestures, err)
	}
	res.Renamed = true
	return res, nil
}

func (s *Service) SetThreadAccessFromInterface(ctx context.Context, actor domain.Actor, threadID int64, rawAccess string) (domain.ThreadAccessOutcome, error) {
	visible, err := s.loadOperableThread(ctx, actor, threadID, domain.ThreadActionManageParticipants)
	if err != nil {
		return domain.ThreadAccessOutcome{}, err
	}
	access, err := parseThreadAccess(rawAccess)
	if err != nil {
		return domain.ThreadAccessOutcome{}, err
	}
	if ref := domain.ValidateThreadAccessChange(visible.State, visible.Scope, access); ref != nil {
		return domain.ThreadAccessOutcome{}, ref
	}
	return s.writeThreadAccess(ctx, actor, threadAccessChange{
		threadID:    threadID,
		ownerUserID: visible.OwnerUserID,
		teamID:      visible.TeamID,
		current:     visible.Access,
		access:      access,
	})
}

func (s *Service) OpenThreadToTeam(ctx context.Context, actor domain.Actor, threadID int64, confirm bool) error {
	visible, err := s.LoadVisibleThread(ctx, actor.UserID, threadID)
	if err != nil {
		return err
	}
	if !confirm {
		return domain.Conflict(apiv3.CodeInvalidField, "Confirmation is required to open this thread to the entire team.", "Resend with {\"confirm\": true}.")
	}
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		participates, err := s.stores.ThreadState.IsAgentThreadParticipant(ctx, threadID, actor.AgentID)
		if err != nil {
			return err
		}
		if !participates {
			return domain.NotFound(apiv3.CodeNotFound, "Thread was not found.", "Verify the thread ID.")
		}
	}
	if err := s.refuseAgentWidening(ctx, actor, threadID); err != nil {
		return err
	}
	if visible.Scope != domain.ThreadScopeTeam {
		return domain.Conflict(apiv3.CodeInvalidField, "Only team-scoped threads can be opened to the team.", "Verify thread scope.")
	}
	if _, err := s.loadOperableThread(ctx, actor, threadID, domain.ThreadActionOpenTeamThread); err != nil {
		return err
	}
	return s.stores.ThreadState.OpenThreadToTeam(ctx, threadID)
}
