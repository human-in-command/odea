package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) makeWakeup(ctx context.Context, actor domain.Actor, in CreateWakeupInput) (CreateWakeupResult, error) {
	if !actor.IsAuthenticated() {
		return CreateWakeupResult{}, domain.ErrUnauthorized
	}
	body, targetSeats, targetSelf, sched, ref := s.validateCreateWakeupInput(actor, in)
	if ref != nil {
		return CreateWakeupResult{}, ref
	}

	var (
		thread      domain.Thread
		created     domain.Wakeup
		sysMsgID    int64
		notifyMach  []int64
		notifyUsers []int64
	)

	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		now := s.clock.Now().UTC()
		th, _, err := s.loadAuthorizedThread(txCtx, actor, in.ThreadID, true)
		if err != nil {
			return err
		}
		if ref := checkWakeupThreadState(th); ref != nil {
			return ref
		}
		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}
		targetCrewID, targetLineageID, err := s.resolveWakeupScopeTargets(txCtx, th.ID, actor, targetSeats, targetSelf)
		if err != nil {
			return err
		}

		asked := domain.AskGesture(domain.StructureGestureWake, th.ID, actor)
		asked.Self = targetSelf
		asked.TargetSeats = targetSeats
		if err := s.observeGesture(txCtx, asked); err != nil {
			return err
		}

		firstFire := sched.FirstFireAt
		endsAt := sched.EndsAt
		nextFire := firstFire
		wk, err := s.stores.Wakeups.CreateWakeup(txCtx, domain.Wakeup{
			ThreadID:        th.ID,
			Body:            body,
			FirstFireAt:     firstFire,
			IntervalSeconds: sched.IntervalSeconds,
			Days:            sched.Days,
			EndsAt:          &endsAt,
			NextFireAt:      &nextFire,
			SetByAgent:      ident.agentID,
			SetBySession:    ident.sessionID,
			SetAt:           now,
			State:           string(domain.WakeupStateActive),
			TargetCrewID:    targetCrewID,
			TargetSeats:     targetSeats,
			TargetLineageID: targetLineageID,
		})
		if err != nil {
			return err
		}
		sysMsg, err := s.postWakeupSetLine(txCtx, th, actor, ident, wk, body, now)
		if err != nil {
			return err
		}
		if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
			return err
		}
		parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		thread = th
		created = wk
		sysMsgID = sysMsg.ID
		notifyMach, notifyUsers = collectAudience(th, parts)
		return nil
	})
	if err != nil {
		return CreateWakeupResult{}, err
	}

	s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveWakeupScheduled{
		ThreadID: thread.ID, Number: created.Number,
	}, s.clock.Now().UTC())

	return CreateWakeupResult{
		Wakeup:          created,
		SystemMessageID: sysMsgID,
	}, nil
}

func (s *Service) validateCreateWakeupInput(actor domain.Actor, input CreateWakeupInput) (string, []domain.SeatKey, bool, domain.WakeupScheduleResult, *domain.Refusal) {
	body, ref := domain.ValidateWakeupBody(input.Body)
	if ref != nil {
		return "", nil, false, domain.WakeupScheduleResult{}, ref
	}
	targetSeats, targetSelf, ref := domain.ValidateWakeupTargets(input.Seats, input.Self)
	if ref != nil {
		return "", nil, false, domain.WakeupScheduleResult{}, ref
	}
	if targetSelf && (actor.Kind != domain.ActorSession || actor.SessionID <= 0) {
		return "", nil, false, domain.WakeupScheduleResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Only an agent session can schedule a wake-up for itself ('self').",
			"Run this from an agent session, or omit 'self'.",
			apiv3.FieldProblem{Name: "self", Problem: "requires an agent session"},
		)
	}
	sched, ref := domain.ParseWakeupScheduleSpec(domain.WakeupScheduleSpec{
		In:            input.In,
		To:            input.To,
		At:            input.At,
		Every:         input.Every,
		EveryInterval: input.EveryInterval,
		Until:         input.Until,
		Times:         input.Times,
		Location:      s.location,
	}, s.clock.Now().UTC())
	if ref != nil {
		return "", nil, false, domain.WakeupScheduleResult{}, ref
	}
	return body, targetSeats, targetSelf, sched, nil
}

func checkWakeupThreadState(thread domain.Thread) error {
	if thread.State == domain.ThreadStateClosed {
		return domain.Conflict(
			apiv3.CodeThreadClosed,
			"Cannot schedule a wakeup on a closed thread.",
			"Reopen the thread first.",
		)
	}
	if thread.State == domain.ThreadStateArchived {
		return domain.Conflict(
			apiv3.CodeThreadArchived,
			"Cannot schedule a wakeup on an archived thread.",
			"Open a new thread instead.",
		)
	}
	return nil
}

func (s *Service) resolveWakeupScopeTargets(ctx context.Context, threadID int64, actor domain.Actor, targetSeats []domain.SeatKey, targetSelf bool) (*int64, *int64, error) {
	if targetSelf {
		lid, err := s.stores.Wakeups.ResolveSessionLineageID(ctx, actor.SessionID)
		if err != nil {
			return nil, nil, err
		}
		if lid <= 0 {
			return nil, nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"This session has no lineage to target with 'self'.",
				"Omit 'self' or restart the session.",
				apiv3.FieldProblem{Name: "self", Problem: "session has no lineage"},
			)
		}
		return nil, &lid, nil
	}
	if len(targetSeats) > 0 {
		if s.stores.PlanWakeups == nil {
			return nil, nil, seatWakeupUnavailableRefusal()
		}
		audience, activeCrew, err := s.stores.PlanWakeups.FindThreadCrewAudience(ctx, threadID, actor.SessionID)
		if err != nil {
			return nil, nil, err
		}
		if !activeCrew || !audience.Includes(actor) {
			return nil, nil, seatWakeupUnavailableRefusal()
		}
		origin, plan, isRemoved, found, err := s.stores.Wakeups.FindThreadCrewPlan(ctx, threadID)
		if err != nil {
			return nil, nil, err
		}
		if !found || isRemoved {
			return nil, nil, seatWakeupUnavailableRefusal()
		}
		if seatRef := domain.ValidateWakeupSeatsInThreadPlan(targetSeats, origin, plan); seatRef != nil {
			return nil, nil, seatRef
		}
		return &origin.CrewID, nil, nil
	}
	return nil, nil, nil
}

func seatWakeupUnavailableRefusal() *domain.Refusal {
	return domain.InvalidInput(
		apiv3.CodeInvalidField,
		"Seat-targeted wake-ups are only available in open crew threads.",
		"Omit 'seats', or schedule the wake-up in a thread of an active crew.",
		apiv3.FieldProblem{Name: "seats", Problem: "thread does not belong to an active crew"},
	)
}

func wakeupSetContent(thread domain.Thread, wakeup domain.Wakeup, handle string) string {
	content := fmt.Sprintf("Wakeup #%d scheduled for %s.", wakeup.Number, wakeup.FirstFireAt.UTC().Format(time.RFC3339))
	if thread.TeamID == nil && handle != "" {
		content = fmt.Sprintf("Wakeup #%d scheduled for %s by %s.", wakeup.Number, wakeup.FirstFireAt.UTC().Format(time.RFC3339), handle)
	}
	return content
}

func (s *Service) postWakeupSetLine(txCtx context.Context, thread domain.Thread, actor domain.Actor, ident resolvedActorIdentity, wakeup domain.Wakeup, body string, now time.Time) (domain.Message, error) {
	wakeEvent, wakeData, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:      domain.EventActorOf(actor, ident.handle),
		Cadence:    domain.WakeCadenceLabel(wakeup.IntervalSeconds, wakeup.Days),
		HasNumber:  true,
		NextFireAt: wakeup.FirstFireAt.UTC().Format(time.RFC3339),
		Number:     wakeup.Number,
		Seats:      wakeup.TargetSeats,
		Self:       wakeup.TargetLineageID != nil,
		Text:       body,
		What:       domain.WakeWhatSet,
	})
	if err != nil {
		return domain.Message{}, err
	}
	return s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        thread.ID,
		OwnerUserID:     thread.OwnerUserID,
		TeamID:          thread.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &ident.agentID,
		CausedBySession: ident.sessionID,
		Content:         wakeupSetContent(thread, wakeup, ident.handle),
		Event:           wakeEvent,
		EventData:       wakeData,
		CreatedAt:       now,
	})
}

func (s *Service) ListWakeups(ctx context.Context, actor domain.Actor, threadID int64, includeAll bool) ([]domain.Wakeup, error) {
	th, _, err := s.loadAuthorizedThread(ctx, actor, threadID, false)
	if err != nil {
		return nil, err
	}
	items, err := s.stores.Wakeups.ListWakeups(ctx, th.ID, includeAll)
	if err != nil {
		return nil, err
	}
	hasSeats := false
	for _, it := range items {
		if len(it.TargetSeats) > 0 {
			hasSeats = true
			break
		}
	}
	showSeats := false
	if hasSeats {
		showSeats, err = s.IsThreadCrewAudience(ctx, actor, th.ID)
		if err != nil {
			return nil, err
		}
	}
	for i := range items {
		if th.TeamID != nil {
			items[i].WithdrawnByAgent = 0
			items[i].WithdrawnByName = ""
			items[i].WithdrawnByMachine = ""
			items[i].WithdrawnByType = ""
		}
		if !showSeats {
			items[i].TargetSeats = nil
		}
	}
	return items, nil
}

func (s *Service) DeleteWakeup(ctx context.Context, actor domain.Actor, threadID int64, number int) (DeleteWakeupResult, error) {
	if !actor.IsAuthenticated() {
		return DeleteWakeupResult{}, domain.ErrUnauthorized
	}
	if number <= 0 {
		return DeleteWakeupResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Wakeup number must be a positive integer.",
			"Provide a valid wakeup number.",
			apiv3.FieldProblem{Name: "number", Problem: "must be a positive integer"},
		)
	}
	now := s.clock.Now().UTC()
	var (
		thread      domain.Thread
		sysMsgID    int64
		notifyMach  []int64
		notifyUsers []int64
	)

	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		th, _, err := s.loadAuthorizedThread(txCtx, actor, threadID, true)
		if err != nil {
			return err
		}
		if s.stores.PlanWakeups != nil {
			access, isPlan, err := s.stores.PlanWakeups.FindCrewWakeupAccess(txCtx, th.ID, number)
			if err != nil {
				return err
			}
			if isPlan {
				if ref := domain.CheckPlanWakeupWithdraw(actor, access); ref != nil {
					return ref
				}
			}
		}
		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}

		if _, err := s.stores.Wakeups.WithdrawWakeup(txCtx, th.ID, number, "withdrawn", now); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(
					apiv3.CodeNotFound,
					fmt.Sprintf("Wakeup #%d was not found in thread %d.", number, th.ID),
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

		sysMsg, err := s.postWakeupWithdrawnLine(txCtx, th, actor, ident, number, now)
		if err != nil {
			return err
		}
		if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &sysMsg.ID, now); err != nil {
			return err
		}

		parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
		if err != nil {
			return err
		}
		thread = th
		sysMsgID = sysMsg.ID
		notifyMach, notifyUsers = collectAudience(th, parts)
		return nil
	})
	if err != nil {
		return DeleteWakeupResult{}, err
	}

	s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveWakeupWithdrawn{
		ThreadID: thread.ID, Number: number,
	}, now)

	return DeleteWakeupResult{
		ThreadID:        thread.ID,
		Number:          number,
		SystemMessageID: sysMsgID,
	}, nil
}

func (s *Service) postWakeupWithdrawnLine(txCtx context.Context, th domain.Thread, actor domain.Actor, ident resolvedActorIdentity, number int, now time.Time) (domain.Message, error) {
	wakeActor := domain.SystemEventActor()
	if th.TeamID == nil {
		wakeActor = domain.EventActorOf(actor, ident.handle)
	}
	wakeEvent, wakeData, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:     wakeActor,
		HasNumber: true,
		Number:    number,
		Reason:    "withdrawn",
		What:      domain.WakeWhatStop,
	})
	if err != nil {
		return domain.Message{}, err
	}
	content := fmt.Sprintf("Wakeup #%d withdrawn.", number)
	if th.TeamID == nil && ident.handle != "" {
		content = fmt.Sprintf("Wakeup #%d withdrawn by %s.", number, ident.handle)
	}
	return s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &ident.agentID,
		CausedBySession: ident.sessionID,
		Content:         content,
		Event:           wakeEvent,
		EventData:       wakeData,
		CreatedAt:       now,
	})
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
