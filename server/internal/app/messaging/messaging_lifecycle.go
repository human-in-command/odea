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

// SetThreadGoal sets or updates a thread's goal. Resubmitting the unchanged
// goal is treated identically to ConfirmThreadGoal.
func (s *Service) SetThreadGoal(
	ctx context.Context,
	actor domain.Actor,
	threadID int64,
	goal string,
	requireOperable bool,
) (domain.ThreadGoalResult, error) {
	return s.applyThreadGoal(ctx, actor, threadID, goal, false, requireOperable)
}

// ConfirmThreadGoal confirms that a thread's current goal still holds without
// rewriting its text, recording an attributed silent system line and resetting
// goal_reviewed_at without bumping last_activity_at.
func (s *Service) ConfirmThreadGoal(
	ctx context.Context,
	actor domain.Actor,
	threadID int64,
	requireOperable bool,
) (domain.ThreadGoalResult, error) {
	return s.applyThreadGoal(ctx, actor, threadID, "", true, requireOperable)
}

// CountGoalMessagesSince returns the number of non-system, non-deleted,
// non-archived messages posted in threadID strictly after since.
func (s *Service) CountGoalMessagesSince(ctx context.Context, threadID int64, since time.Time) (int, error) {
	return s.stores.Conduct.CountNonSystemMessagesSince(ctx, threadID, since)
}

func (s *Service) CountGoalRemindersSince(ctx context.Context, threadID int64, since time.Time) (int, error) {
	return s.stores.Reminders.CountGoalRemindersSince(ctx, threadID, since)
}

func (s *Service) applyThreadGoal(
	ctx context.Context,
	actor domain.Actor,
	threadID int64,
	requestedGoal string,
	confirmOnly bool,
	requireOperable bool,
) (domain.ThreadGoalResult, error) {
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		return domain.ThreadGoalResult{}, domain.ErrUnauthorized
	}
	if !confirmOnly {
		if _, err := domain.ValidateGoal(requestedGoal); err != nil {
			return domain.ThreadGoalResult{}, err
		}
	}
	now := s.clock.Now().UTC()
	var (
		res           domain.ThreadGoalResult
		th            domain.Thread
		notifyMach    []int64
		notifyUsers   []int64
		goalAgentID   *int64
		goalSessionID *int64
		goalOwnerID   *int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		loaded, err := s.lockAuthorizedThreadForGoalAction(txCtx, actor, threadID, requireOperable, confirmOnly)
		if err != nil {
			return err
		}
		decision, err := domain.DecideGoalUpdate(loaded.ID, loaded.Goal, requestedGoal, confirmOnly)
		if err != nil {
			return err
		}
		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}
		authorHandle := strings.TrimSpace(ident.handle)
		var causedByAgent *int64
		if ident.agentID > 0 {
			aid := ident.agentID
			causedByAgent = &aid
		}
		content, rawEventData, err := buildThreadGoalEvent(actor, decision, authorHandle)
		if err != nil {
			return err
		}
		if !decision.Confirmed {
			s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureRenameThread, loaded.ID, actor))
		}
		sysMsgID, err := s.stores.ThreadLifecycle.ApplyThreadGoal(txCtx, messagingports.ApplyThreadGoalInput{
			ThreadID:         loaded.ID,
			OwnerUserID:      loaded.OwnerUserID,
			TeamID:           loaded.TeamID,
			Goal:             decision.TargetGoal,
			Confirmed:        decision.Confirmed,
			ReviewedAt:       now,
			ReviewedBy:       authorHandle,
			CausedByAgent:    causedByAgent,
			CausedBySession:  ident.sessionID,
			SystemContent:    content,
			SystemEventData:  rawEventData,
			BumpLastActivity: !decision.Confirmed,
		})
		if err != nil {
			return err
		}
		parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, loaded.ID)
		if err != nil {
			return err
		}
		notifyMach, notifyUsers = collectAudience(loaded, parts)
		th = loaded
		goalAgentID = causedByAgent
		goalSessionID = ident.sessionID
		goalOwnerID = shared.ResolveOwnerID(loaded.OwnerUserID, actor.UserID)
		res = domain.ThreadGoalResult{
			ThreadID:        loaded.ID,
			Subject:         loaded.Subject,
			State:           loaded.State,
			Goal:            decision.TargetGoal,
			Confirmed:       decision.Confirmed,
			ReviewedAt:      now,
			ReviewedBy:      authorHandle,
			SystemMessageID: sysMsgID,
		}
		return nil
	})
	if err != nil {
		return domain.ThreadGoalResult{}, err
	}
	s.publishThreadEvent(ctx, th, notifyMach, notifyUsers, domain.LiveMessagePosted{ThreadID: res.ThreadID, MessageID: res.SystemMessageID}, now)
	origin := "set_goal"
	if res.Confirmed {
		origin = "confirm_goal"
	}
	shared.RecordGoalConduct(ctx, s.conductRepo, s.logger, res.ThreadID, res.Goal, res.Confirmed, origin, goalAgentID, goalSessionID, goalOwnerID, now)
	return res, nil
}

func (s *Service) lockAuthorizedThreadForGoal(txCtx context.Context, actor domain.Actor, threadID int64, requireOperable bool) (domain.Thread, error) {
	return s.lockAuthorizedThreadForGoalAction(txCtx, actor, threadID, requireOperable, false)
}

func (s *Service) lockAuthorizedThreadForGoalAction(txCtx context.Context, actor domain.Actor, threadID int64, requireOperable, confirmOnly bool) (domain.Thread, error) {
	if err := s.stores.ThreadWrites.LockThread(txCtx, threadID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Thread{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", threadID),
				"Verify the thread ID and retry.",
			)
		}
		return domain.Thread{}, err
	}
	loaded, _, err := s.loadAuthorizedThread(txCtx, actor, threadID, true)
	if err != nil {
		return domain.Thread{}, err
	}
	if requireOperable && actor.Kind == domain.ActorOperator {
		isMember := false
		if loaded.Scope == domain.ThreadScopeTeam && loaded.TeamID != nil && *loaded.TeamID > 0 {
			var mErr error
			isMember, mErr = s.stores.TeamMembership.IsTeamMember(txCtx, *loaded.TeamID, actor.UserID)
			if mErr != nil {
				return domain.Thread{}, mErr
			}
		}
		action := domain.ThreadActionChangeGoal
		if confirmOnly {
			action = domain.ThreadActionConfirmGoal
		}
		participantsOnly := loaded.Scope == domain.ThreadScopeTeam && loaded.TeamVisibility == "participants"
		if !domain.CanPerformThreadAction(action, domain.ThreadActionRelation{
			TeamThread:           loaded.Scope == domain.ThreadScopeTeam,
			Owner:                loaded.OwnerUserID != nil && *loaded.OwnerUserID == actor.UserID,
			TeamMember:           isMember,
			Participant:          participantsOnly,
			TeamParticipantsOnly: participantsOnly,
		}) {
			return domain.Thread{}, threadNotOperable(loaded.ID)
		}
	}
	if loaded.State == domain.ThreadStateArchived {
		return domain.Thread{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Archived threads cannot be modified.",
			"Choose an active thread.",
		)
	}
	return loaded, nil
}

func buildThreadGoalEvent(actor domain.Actor, decision domain.GoalUpdateDecision, authorHandle string) (string, []byte, error) {
	action := domain.GoalActionSet
	if decision.Confirmed {
		action = domain.GoalActionConfirm
	} else if decision.OldGoal != "" {
		action = domain.GoalActionReplace
	}
	ev := domain.GoalEvent{
		Action:    action,
		Actor:     domain.EventActorOf(actor, authorHandle),
		Confirmed: decision.Confirmed,
		Goal:      decision.TargetGoal,
	}
	content := "Thread goal set: " + decision.TargetGoal
	if decision.Confirmed {
		if authorHandle != "" {
			content = fmt.Sprintf("Thread goal confirmed by %s: %s", authorHandle, decision.TargetGoal)
		} else {
			content = "Thread goal confirmed: " + decision.TargetGoal
		}
	} else {
		ev.Previous = decision.OldGoal
	}
	_, rawEventData, err := domain.EncodeEventFields(ev)
	if err != nil {
		return "", nil, err
	}
	return content, rawEventData, nil
}

func (s *Service) CloseThread(ctx context.Context, actor domain.Actor, in CloseThreadInput) (domain.ThreadDetail, error) {
	if !actor.IsAuthenticated() {
		return domain.ThreadDetail{}, domain.ErrUnauthorized
	}
	now := s.clock.Now().UTC()
	closed, parts, notifyMach, notifyUsers, threadOwnerID, err := s.closeThreadInTx(ctx, domain.ThreadStateFromAPI, actor, in, now)
	if err != nil {
		shared.RecordConductGuardrailBlock(ctx, s.conductRepo, s.logger, actor, in.ThreadID, threadOwnerID, "close_thread", now, err)
		return domain.ThreadDetail{}, err
	}
	s.publishThreadEvent(ctx, closed, notifyMach, notifyUsers, domain.LiveThreadStateChanged{ThreadID: closed.ID, State: string(closed.State)}, now)
	return s.buildThreadDetail(ctx, closed, parts)
}

// loadThreadForClose loads the thread a close acts on. The session that opened a
// thread for others keeps the right to close it without being a participant; any
// other actor goes through the usual admission.
func (s *Service) loadThreadForClose(ctx context.Context, actor domain.Actor, threadID int64) (domain.Thread, error) {
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		th, err := s.loadThreadForAuthorization(ctx, threadID)
		if err != nil {
			return domain.Thread{}, err
		}
		absent, err := s.isAbsentCreator(ctx, actor, th)
		if err != nil {
			return domain.Thread{}, err
		}
		if absent {
			return th, nil
		}
	}
	th, _, err := s.loadAuthorizedThread(ctx, actor, threadID, true)
	return th, err
}

func (s *Service) isAbsentCreator(ctx context.Context, actor domain.Actor, th domain.Thread) (bool, error) {
	var sessionID *int64
	if actor.SessionID > 0 {
		sid := actor.SessionID
		sessionID = &sid
	}
	if !domain.IsCreatorSession(th, actor.AgentID, sessionID) {
		return false, nil
	}
	sid := actor.SessionID
	if _, found, err := s.stores.ParticipantReads.FindParticipant(ctx, th.ID, actor.AgentID, &sid); err != nil || found {
		return false, err
	}
	opened, err := s.stores.ThreadQueries.OpenedWithoutCreator(ctx, th.ID)
	if err != nil {
		return false, err
	}
	if !domain.CreatorMayCloseWithoutEntering(th, actor.AgentID, sessionID, opened) {
		return false, nil
	}
	return s.sessionThreadAdmitted(ctx, actor, th)
}

func (s *Service) closeThreadInTx(ctx context.Context, entry domain.ThreadStateEntry, actor domain.Actor, in CloseThreadInput, now time.Time) (domain.Thread, []domain.ThreadParticipant, []int64, []int64, *int64, error) {
	var (
		closed        domain.Thread
		parts         []domain.ThreadParticipant
		notifyMach    []int64
		notifyUsers   []int64
		threadOwnerID *int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.ThreadWrites.LockThread(txCtx, in.ThreadID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(
					apiv3.CodeNotFound,
					fmt.Sprintf("Thread %d was not found.", in.ThreadID),
					"Verify the thread ID and retry.",
				)
			}
			return err
		}
		th, err := s.loadThreadForStateChange(txCtx, entry, actor, in.ThreadID, domain.ThreadActionClose)
		if err != nil {
			return err
		}
		threadOwnerID = th.OwnerUserID
		pending, err := s.stores.Requests.CountPendingRequests(txCtx, th.ID)
		if err != nil {
			return err
		}
		conclusion, ref := domain.ValidateThreadClose(entry, th, in.Conclusion, in.Confirm, pending)
		if ref != nil {
			return ref
		}
		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}
		reason := "voluntary"
		if actor.Kind == domain.ActorOperator {
			reason = "operator"
		}
		s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureCloseThread, th.ID, actor))
		updated, err := s.stores.ThreadLifecycle.CloseThread(txCtx, th.ID, ident.agentID, reason, conclusion, now)
		if err != nil {
			return err
		}
		var revokedBy *int64
		if actor.UserID > 0 {
			uid := actor.UserID
			revokedBy = &uid
		}
		updated, err = s.recordThreadClose(txCtx, entry, th, updated, ident, actor, revokedBy, conclusion, now)
		if err != nil {
			return err
		}
		allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		closed = updated
		parts = allParts
		notifyMach, notifyUsers = collectAudience(updated, allParts)
		return nil
	})
	if err != nil {
		return domain.Thread{}, nil, nil, nil, threadOwnerID, err
	}
	return closed, parts, notifyMach, notifyUsers, threadOwnerID, nil
}

func (s *Service) recordThreadClose(txCtx context.Context, entry domain.ThreadStateEntry, th domain.Thread, updated domain.Thread, ident resolvedActorIdentity, actor domain.Actor, revokedBy *int64, conclusion string, now time.Time) (domain.Thread, error) {
	if err := s.stores.ThreadGrants.RevokeThreadAgentGrants(txCtx, th.ID, revokedBy, now); err != nil {
		return updated, err
	}
	if err := s.stores.PendingInvites.CancelPendingAgentInvitesForThread(txCtx, th.ID, now); err != nil {
		return updated, err
	}
	if err := s.stopWakeupsOnThreadClose(txCtx, th, actor, ident, now); err != nil {
		return updated, err
	}
	closedEvent, closedData, err := domain.EncodeEventFields(domain.ClosedEvent{
		Actor:      domain.EventActorOf(actor, ident.handle),
		Conclusion: conclusion,
	})
	if err != nil {
		return updated, err
	}
	content, decisionText := domain.ThreadCloseLines(entry, conclusion)
	sysMsg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &ident.agentID,
		CausedBySession: ident.sessionID,
		Content:         content,
		Event:           closedEvent,
		EventData:       closedData,
		CreatedAt:       now,
	})
	if err != nil {
		return updated, err
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
		return updated, err
	}
	updated.LastMessageID = &sysMsg.ID
	if _, err := s.stores.Conduct.CreateDecision(txCtx, domain.Decision{
		ThreadID:    th.ID,
		Kind:        "close",
		Text:        decisionText,
		SaidByHuman: actor.Kind == domain.ActorOperator,
		AuthorAgent: &ident.agentID,
		SessionID:   ident.sessionID,
		MessageID:   &sysMsg.ID,
		CreatedAt:   now,
	}); err != nil {
		return updated, err
	}
	return updated, nil
}

func (s *Service) stopWakeupsOnThreadClose(txCtx context.Context, th domain.Thread, actor domain.Actor, ident resolvedActorIdentity, now time.Time) error {
	if s.stores.Wakeups == nil {
		return nil
	}
	stoppedNumbers, err := s.stores.Wakeups.StopActiveWakeupsForThread(txCtx, th.ID, "thread_closed", now)
	if err != nil {
		return err
	}
	for _, num := range stoppedNumbers {
		var wakeActor domain.EventActor
		if th.TeamID == nil {
			wakeActor = domain.EventActorOf(actor, ident.handle)
		} else {
			wakeActor = domain.SystemEventActor()
		}
		wakeEvent, evData, err := domain.EncodeEventFields(domain.WakeEvent{
			Actor:     wakeActor,
			HasNumber: true,
			Number:    num,
			Reason:    "thread_closed",
			What:      domain.WakeWhatStop,
		})
		if err != nil {
			return err
		}
		if _, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
			ThreadID:        th.ID,
			OwnerUserID:     th.OwnerUserID,
			TeamID:          th.TeamID,
			Kind:            domain.MessageKindSystem,
			CausedByAgent:   &ident.agentID,
			CausedBySession: ident.sessionID,
			Content:         fmt.Sprintf("Wake-up #%d stopped (thread_closed).", num),
			Event:           wakeEvent,
			EventData:       evData,
			CreatedAt:       now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ReopenThread(ctx context.Context, actor domain.Actor, in ReopenThreadInput) (domain.ThreadDetail, error) {
	if !actor.IsAuthenticated() {
		return domain.ThreadDetail{}, domain.ErrUnauthorized
	}
	now := s.clock.Now().UTC()
	reopened, parts, notifyMach, notifyUsers, err := s.reopenThreadInTx(ctx, domain.ThreadStateFromAPI, actor, in, now)
	if err != nil {
		return domain.ThreadDetail{}, err
	}
	s.publishThreadEvent(ctx, reopened, notifyMach, notifyUsers, domain.LiveThreadStateChanged{ThreadID: reopened.ID, State: string(reopened.State)}, now)
	return s.buildThreadDetail(ctx, reopened, parts)
}

func (s *Service) reopenThreadInTx(ctx context.Context, entry domain.ThreadStateEntry, actor domain.Actor, in ReopenThreadInput, now time.Time) (domain.Thread, []domain.ThreadParticipant, []int64, []int64, error) {
	var (
		reopened    domain.Thread
		parts       []domain.ThreadParticipant
		notifyMach  []int64
		notifyUsers []int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.ThreadWrites.LockThread(txCtx, in.ThreadID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(
					apiv3.CodeNotFound,
					fmt.Sprintf("Thread %d was not found.", in.ThreadID),
					"Verify the thread ID and retry.",
				)
			}
			return err
		}
		th, err := s.loadThreadForStateChange(txCtx, entry, actor, in.ThreadID, domain.ThreadActionReopen)
		if err != nil {
			return err
		}
		reason, ref := domain.ValidateThreadReopen(entry, th, in.Reason)
		if ref != nil {
			return ref
		}
		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}
		s.observeGesture(txCtx, domain.AskGesture(domain.StructureGestureReopenThread, th.ID, actor))
		updated, err := s.stores.ThreadLifecycle.ReopenThread(txCtx, th.ID, now)
		if err != nil {
			return err
		}
		updated, err = s.postReopenThreadMessage(txCtx, entry, th, updated, ident, actor, reason, now)
		if err != nil {
			return err
		}
		if err := s.restoreStandingThreadWakeupsOnReopen(txCtx, th.ID, now); err != nil {
			return err
		}
		allParts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		reopened = updated
		parts = allParts
		notifyMach, notifyUsers = collectAudience(updated, allParts)
		return nil
	})
	if err != nil {
		return domain.Thread{}, nil, nil, nil, err
	}
	return reopened, parts, notifyMach, notifyUsers, nil
}

func (s *Service) postReopenThreadMessage(txCtx context.Context, entry domain.ThreadStateEntry, th domain.Thread, updated domain.Thread, ident resolvedActorIdentity, actor domain.Actor, reason string, now time.Time) (domain.Thread, error) {
	content, decisionText := domain.ThreadReopenLines(entry, reason)
	reopenedEvent, reopenedData, err := domain.EncodeEventFields(domain.ReopenedEvent{Actor: domain.EventActorOf(actor, ident.handle), Reason: reason})
	if err != nil {
		return updated, err
	}
	sysMsg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &ident.agentID,
		CausedBySession: ident.sessionID,
		Content:         content,
		Event:           reopenedEvent,
		EventData:       reopenedData,
		CreatedAt:       now,
	})
	if err != nil {
		return updated, err
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
		return updated, err
	}
	updated.LastMessageID = &sysMsg.ID
	if _, err := s.stores.Conduct.CreateDecision(txCtx, domain.Decision{
		ThreadID:    th.ID,
		Kind:        "reopen",
		Text:        decisionText,
		SaidByHuman: actor.Kind == domain.ActorOperator,
		AuthorAgent: &ident.agentID,
		SessionID:   ident.sessionID,
		MessageID:   &sysMsg.ID,
		CreatedAt:   now,
	}); err != nil {
		return updated, err
	}
	return updated, nil
}

func (s *Service) restoreStandingThreadWakeupsOnReopen(ctx context.Context, threadID int64, now time.Time) error {
	if s.stores.PlanWakeups == nil || s.stores.Wakeups == nil {
		return nil
	}
	origin, plan, isRemoved, found, err := s.stores.Wakeups.FindThreadCrewPlan(ctx, threadID)
	if err != nil || !found || isRemoved || origin.Kind != domain.StructureObjectThread || !origin.IsKept {
		return err
	}
	var desired []domain.PlanWakeup
	for _, pt := range plan.Threads {
		if pt.Key == origin.Key {
			desired = pt.Wakeups
			break
		}
	}
	if len(desired) == 0 {
		return nil
	}
	existing, err := s.stores.PlanWakeups.ListPlanWakeups(ctx, threadID)
	if err != nil {
		return err
	}
	change := domain.SettlePlanWakeups(origin.CrewID, threadID, origin.CrewName, existing, desired, desired, now, s.location)
	if err := s.stores.PlanWakeups.StopPlanWakeups(ctx, change.StopIDs, "plan_changed", now); err != nil {
		return err
	}
	return s.stores.PlanWakeups.CreatePlanWakeups(ctx, origin, change.Create)
}
