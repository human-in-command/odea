package messaging

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type ResumeWakeupResult struct {
	Wakeup                domain.Wakeup
	MissedReportMessageID *int64
}

func (s *Service) PauseWakeup(ctx context.Context, actor domain.Actor, threadID int64, number int) (domain.Wakeup, error) {
	if !actor.IsAuthenticated() {
		return domain.Wakeup{}, domain.ErrUnauthorized
	}
	if number <= 0 {
		return domain.Wakeup{}, invalidWakeupNumber()
	}
	if s.wakeupPauses == nil {
		return domain.Wakeup{}, domain.Unavailable(errors.New("wakeup pause is not configured"))
	}
	now := s.clock.Now().UTC()
	var paused domain.Wakeup
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		thread, pauseCtx, err := s.authorizeWakeupPause(txCtx, actor, threadID, number, false)
		if err != nil {
			return err
		}
		var bySeat domain.SeatKey
		if actor.Kind == domain.ActorSession {
			bySeat = pauseCtx.Caller.Seat
		}
		wakeup, err := s.wakeupPauses.PauseWakeup(txCtx, thread.ID, number, bySeat, now)
		if err != nil {
			return mapWakeupPauseErr(err, thread.ID, number)
		}
		paused = wakeup
		return nil
	})
	return paused, err
}

func (s *Service) ResumeWakeup(ctx context.Context, actor domain.Actor, threadID int64, number int) (ResumeWakeupResult, error) {
	if !actor.IsAuthenticated() {
		return ResumeWakeupResult{}, domain.ErrUnauthorized
	}
	if number <= 0 {
		return ResumeWakeupResult{}, invalidWakeupNumber()
	}
	if s.wakeupPauses == nil {
		return ResumeWakeupResult{}, domain.Unavailable(errors.New("wakeup pause is not configured"))
	}
	now := s.clock.Now().UTC()
	var (
		thread      domain.Thread
		resumed     domain.Wakeup
		missed      *domain.MissedWakeupNotice
		notifyMach  []int64
		notifyUsers []int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		loaded, _, err := s.authorizeWakeupPause(txCtx, actor, threadID, number, true)
		if err != nil {
			return err
		}
		wakeup, notice, err := s.wakeupPauses.ResumeWakeup(txCtx, loaded.ID, number, now, s.location)
		if err != nil {
			return mapWakeupPauseErr(err, loaded.ID, number)
		}
		thread = loaded
		resumed = wakeup
		missed = notice
		if missed != nil {
			parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, loaded.ID)
			if err != nil {
				return err
			}
			notifyMach, notifyUsers = collectAudience(loaded, parts)
		}
		return nil
	})
	if err != nil {
		return ResumeWakeupResult{}, err
	}
	var reportID *int64
	if missed != nil {
		id := missed.MessageID
		reportID = &id
		s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveMessageCreated{ThreadID: thread.ID}, now)
		s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveWakeupStopped{
			ThreadID: thread.ID,
			WakeupID: missed.WakeupID,
			Number:   missed.Number,
			Reason:   domain.WakeupEndReasonMissedDuringPause,
		}, now)
	}
	return ResumeWakeupResult{Wakeup: resumed, MissedReportMessageID: reportID}, nil
}

func (s *Service) authorizeWakeupPause(
	txCtx context.Context,
	actor domain.Actor,
	threadID int64,
	number int,
	isResume bool,
) (domain.Thread, messagingports.WakeupPauseContext, error) {
	thread, concealIfUnauthorized, err := s.loadThreadForWakeupPause(txCtx, actor, threadID)
	if err != nil {
		return domain.Thread{}, messagingports.WakeupPauseContext{}, err
	}
	if actor.Kind != domain.ActorOperator && (actor.Kind != domain.ActorSession || actor.SessionID <= 0) {
		if concealIfUnauthorized {
			return domain.Thread{}, messagingports.WakeupPauseContext{}, threadNotFound(threadID)
		}
		return domain.Thread{}, messagingports.WakeupPauseContext{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"You cannot pause or resume this wake-up.",
			"Ask the owner.",
		)
	}
	var sessPtr *int64
	if actor.Kind == domain.ActorSession {
		sessID := actor.SessionID
		sessPtr = &sessID
	}
	pauseCtx, err := s.wakeupPauses.ReadWakeupPauseContext(txCtx, thread.ID, number, actor.UserID, sessPtr)
	if err != nil {
		return domain.Thread{}, messagingports.WakeupPauseContext{}, err
	}
	ownerID := pauseCtx.OwnerUserID
	if thread.OwnerUserID != nil {
		ownerID = *thread.OwnerUserID
	}
	if refusal := domain.CheckWakeupPauseAuthority(
		actor, ownerID, pauseCtx.ThreadHasCrew, pauseCtx.Caller, pauseCtx.Plan, pauseCtx.ThreadCrewID, pauseCtx.TargetSeats,
		isResume, pauseCtx.WakeupPaused, pauseCtx.WakeupPausedBySeat,
	); refusal != nil {
		if concealIfUnauthorized {
			return domain.Thread{}, messagingports.WakeupPauseContext{}, threadNotFound(threadID)
		}
		return domain.Thread{}, messagingports.WakeupPauseContext{}, refusal
	}
	if thread.ArchivedAt != nil || thread.State == domain.ThreadStateArchived {
		return domain.Thread{}, messagingports.WakeupPauseContext{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"Cannot pause or resume a wake-up on an archived thread.",
			"Restore or open a new thread instead.",
		)
	}
	return thread, pauseCtx, nil
}

func (s *Service) loadThreadForWakeupPause(txCtx context.Context, actor domain.Actor, threadID int64) (domain.Thread, bool, error) {
	if actor.Kind != domain.ActorSession {
		thread, _, err := s.loadAuthorizedThread(txCtx, actor, threadID, false)
		return thread, false, err
	}
	thread, err := s.loadThreadForAuthorization(txCtx, threadID)
	if err != nil {
		return domain.Thread{}, false, err
	}
	admitted, err := s.sessionThreadAdmitted(txCtx, actor, thread)
	if err != nil {
		return domain.Thread{}, false, err
	}
	concealIfUnauthorized := !admitted
	if !admitted {
		sees, seeErr := s.operatorSeesThread(txCtx, actor, thread)
		if seeErr != nil {
			return domain.Thread{}, false, seeErr
		}
		if !sees {
			return domain.Thread{}, false, threadNotFound(threadID)
		}
	} else if thread.Scope == domain.ThreadScopeTeam && thread.TeamVisibility == "participants" {
		isParticipant := false
		if actor.AgentID > 0 && actor.SessionID > 0 {
			sid := actor.SessionID
			_, found, findErr := s.stores.ParticipantReads.FindParticipant(txCtx, thread.ID, actor.AgentID, &sid)
			if findErr != nil {
				return domain.Thread{}, false, findErr
			}
			isParticipant = found
		}
		if !isParticipant {
			concealIfUnauthorized = true
		}
	}
	return thread, concealIfUnauthorized, nil
}

func invalidWakeupNumber() *domain.Refusal {
	return domain.InvalidInput(
		apiv3.CodeInvalidField,
		"Wakeup number must be a positive integer.",
		"Provide a valid wakeup number.",
		apiv3.FieldProblem{Name: "number", Problem: "must be a positive integer"},
	)
}

func mapWakeupPauseErr(err error, threadID int64, number int) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.NotFound(
			apiv3.CodeNotFound,
			fmt.Sprintf("Wakeup #%d was not found in thread %d.", number, threadID),
			"List active wakeups to verify the wakeup number.",
		)
	}
	if errors.Is(err, domain.ErrConflict) {
		return domain.Conflict(
			apiv3.CodeWakeFinished,
			fmt.Sprintf("Wakeup #%d is already finished or withdrawn.", number),
			"No further action is needed.",
		)
	}
	return err
}
