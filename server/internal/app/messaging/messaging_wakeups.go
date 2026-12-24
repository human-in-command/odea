package messaging

// Thread wakeups.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// CreateWakeup schedules a durable reminder on a thread.
func (s *Service) CreateWakeup(ctx context.Context, actor domain.Actor, in CreateWakeupInput) (CreateWakeupResult, error) {
	if !actor.IsAuthenticated() {
		return CreateWakeupResult{}, domain.ErrUnauthorized
	}
	body, ref := domain.ValidateWakeupBody(in.Body)
	if ref != nil {
		return CreateWakeupResult{}, ref
	}
	now := s.clock.Now().UTC()
	sched, ref := domain.ParseWakeupScheduleSpec(domain.WakeupScheduleSpec{
		In:            in.In,
		To:            in.To,
		At:            in.At,
		Every:         in.Every,
		EveryInterval: in.EveryInterval,
		Until:         in.Until,
		Times:         in.Times,
		Location:      s.location,
	}, now)
	if ref != nil {
		return CreateWakeupResult{}, ref
	}
	firstFire := sched.FirstFireAt
	intervalSec := sched.IntervalSeconds
	endsAt := sched.EndsAt

	var (
		thread      domain.Thread
		created     domain.Wakeup
		sysMsgID    int64
		notifyMach  []int64
		notifyUsers []int64
	)

	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		th, _, err := s.loadAuthorizedThread(txCtx, actor, in.ThreadID, true)
		if err != nil {
			return err
		}
		if th.State == domain.ThreadStateClosed {
			return domain.Conflict(
				apiv3.CodeThreadClosed,
				"Cannot schedule a wakeup on a closed thread.",
				"Reopen the thread first.",
			)
		}
		if th.State == domain.ThreadStateArchived {
			return domain.Conflict(
				apiv3.CodeThreadArchived,
				"Cannot schedule a wakeup on an archived thread.",
				"Open a new thread instead.",
			)
		}

		ident, err := s.resolveActorIdentity(txCtx, actor, now)
		if err != nil {
			return err
		}

		nextFire := firstFire
		wk, err := s.stores.Wakeups.CreateWakeup(txCtx, domain.Wakeup{
			ThreadID:        th.ID,
			Body:            body,
			FirstFireAt:     firstFire,
			IntervalSeconds: intervalSec,
			Days:            sched.Days,
			EndsAt:          endsAt,
			NextFireAt:      &nextFire,
			SetByAgent:      ident.agentID,
			SetBySession:    ident.sessionID,
			SetAt:           now,
			State:           string(domain.WakeupStateActive),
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
	}, now)

	return CreateWakeupResult{
		Wakeup:          created,
		SystemMessageID: sysMsgID,
	}, nil
}

func wakeupSetContent(th domain.Thread, wk domain.Wakeup, handle string) string {
	content := fmt.Sprintf("Wakeup #%d scheduled for %s.", wk.Number, wk.FirstFireAt.UTC().Format(time.RFC3339))
	if th.TeamID == nil && handle != "" {
		content = fmt.Sprintf("Wakeup #%d scheduled for %s by %s.", wk.Number, wk.FirstFireAt.UTC().Format(time.RFC3339), handle)
	}
	return content
}

// postWakeupSetLine writes the system line that says a wakeup was scheduled.
func (s *Service) postWakeupSetLine(txCtx context.Context, th domain.Thread, actor domain.Actor, ident resolvedActorIdentity, wk domain.Wakeup, body string, now time.Time) (domain.Message, error) {
	wakeEvent, wakeData, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor:      domain.EventActorOf(actor, ident.handle),
		Cadence:    domain.WakeCadenceLabel(wk.IntervalSeconds, wk.Days),
		HasNumber:  true,
		NextFireAt: wk.FirstFireAt.UTC().Format(time.RFC3339),
		Number:     wk.Number,
		Text:       body,
		What:       domain.WakeWhatSet,
	})
	if err != nil {
		return domain.Message{}, err
	}
	return s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
		ThreadID:        th.ID,
		OwnerUserID:     th.OwnerUserID,
		TeamID:          th.TeamID,
		Kind:            domain.MessageKindSystem,
		CausedByAgent:   &ident.agentID,
		CausedBySession: ident.sessionID,
		Content:         wakeupSetContent(th, wk, ident.handle),
		Event:           wakeEvent,
		EventData:       wakeData,
		CreatedAt:       now,
	})
}

// ListWakeups returns active (or all) wakeups on a thread.
func (s *Service) ListWakeups(ctx context.Context, actor domain.Actor, threadID int64, includeAll bool) ([]domain.Wakeup, error) {
	th, _, err := s.loadAuthorizedThread(ctx, actor, threadID, false)
	if err != nil {
		return nil, err
	}
	items, err := s.stores.Wakeups.ListWakeups(ctx, th.ID, includeAll)
	if err != nil {
		return nil, err
	}
	if th.TeamID != nil {
		for i := range items {
			items[i].WithdrawnByAgent = 0
			items[i].WithdrawnByName = ""
			items[i].WithdrawnByMachine = ""
			items[i].WithdrawnByType = ""
		}
	}
	return items, nil
}

// DeleteWakeup withdraws an active wakeup by its thread-local number.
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

		var wakeActor domain.EventActor
		if th.TeamID == nil {
			wakeActor = domain.EventActorOf(actor, ident.handle)
		} else {
			wakeActor = domain.SystemEventActor()
		}
		wakeEvent, wakeData, err := domain.EncodeEventFields(domain.WakeEvent{
			Actor:     wakeActor,
			HasNumber: true,
			Number:    number,
			Reason:    "withdrawn",
			What:      domain.WakeWhatStop,
		})
		if err != nil {
			return err
		}
		content := fmt.Sprintf("Wakeup #%d withdrawn.", number)
		if th.TeamID == nil && ident.handle != "" {
			content = fmt.Sprintf("Wakeup #%d withdrawn by %s.", number, ident.handle)
		}
		sysMsg, err := s.stores.MessageWrites.CreateMessage(txCtx, domain.Message{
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
