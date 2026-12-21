package worker

// Worker wakeups, gateways and secrets ticks.

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

// RunWakeupsTick stops wakeups on closed/archived threads and atomically claims
// and fires all active wakeups whose next_fire_at <= now.
func (s *Service) RunWakeupsTick(ctx context.Context) (int, error) {
	var (
		total          int
		events         []pendingThreadEvent
		firedThreadIDs []int64
	)
	now := s.clock.Now().UTC()

	acquired, err := s.withTickLock(ctx, "wakeups", lockKeyWakeups, func(lockCtx context.Context) error {
		stoppedCount, stoppedEvents, err := s.stopWakeupsOnClosedThreads(lockCtx, now)
		if err != nil {
			return err
		}
		total += stoppedCount
		events = append(events, stoppedEvents...)
		firedCount, firedIDs, firedEvents, err := s.processDueWakeups(lockCtx, now)
		if err != nil {
			return err
		}
		total += firedCount
		firedThreadIDs = append(firedThreadIDs, firedIDs...)
		events = append(events, firedEvents...)
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, events, now)
	s.wakeHibernatedThreadsOnWakeups(ctx, firedThreadIDs)
	return total, nil
}

// stopWakeupsOnClosedThreads stops active wakeups left on closed/archived threads.
func (s *Service) stopWakeupsOnClosedThreads(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	closedRows, err := s.stores.Wakeups.ListWakeupsOnClosedThreads(ctx)
	if err != nil {
		return 0, nil, err
	}
	total := 0
	var events []pendingThreadEvent
	for _, w := range closedRows {
		reason := "thread_closed"
		if w.ThreadState == domain.ThreadStateArchived {
			reason = "thread_archived"
		}
		var stopped bool
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			ok, err := s.stores.Wakeups.StopWakeup(txCtx, w.ID, string(domain.WakeupStateStopped), reason, now)
			if err != nil || !ok {
				return err
			}
			stopped = true
			if w.ThreadState != domain.ThreadStateArchived {
				wakeEvent, evData, encErr := domain.EncodeEventFields(domain.WakeEvent{
					HasNumber: true, Number: w.Number, Reason: reason, What: domain.WakeWhatStop,
				})
				if encErr != nil {
					return encErr
				}
				content := fmt.Sprintf("Wake-up #%d stopped (%s).", w.Number, reason)
				_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, w.ThreadID, content, wakeEvent, evData, nil, nil, now)
			}
			return err
		})
		if err != nil {
			return total, events, err
		}
		if stopped {
			total++
			events = append(events, pendingThreadEvent{
				ThreadID:  w.ThreadID,
				EventType: "wakeup.stopped",
				Payload: map[string]any{
					"thread_id": w.ThreadID,
					"wakeup_id": w.ID,
					"number":    w.Number,
					"reason":    reason,
				},
			})
		}
	}
	return total, events, nil
}

// dueWakeupOutcome is the result of processing one due wakeup row.
type dueWakeupOutcome struct {
	totalDelta    int
	event         *pendingThreadEvent
	firedThreadID int64
}

// processDueWakeups atomically claims and processes due wakeups.
func (s *Service) processDueWakeups(ctx context.Context, now time.Time) (int, []int64, []pendingThreadEvent, error) {
	var (
		total          int
		firedThreadIDs []int64
		events         []pendingThreadEvent
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		due, err := s.stores.Wakeups.ClaimDueWakeups(txCtx, now, s.cfg.WakeupBatchLimit)
		if err != nil {
			return err
		}
		for _, w := range due {
			outcome, err := s.processDueWakeup(txCtx, w, now)
			if err != nil {
				return err
			}
			total += outcome.totalDelta
			if outcome.firedThreadID != 0 {
				firedThreadIDs = append(firedThreadIDs, outcome.firedThreadID)
			}
			if outcome.event != nil {
				events = append(events, *outcome.event)
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, nil, err
	}
	return total, firedThreadIDs, events, nil
}

// processDueWakeup stops or fires one claimed due wakeup row.
func (s *Service) processDueWakeup(txCtx context.Context, w workerports.WakeupRow, now time.Time) (dueWakeupOutcome, error) {
	if w.ThreadState != domain.ThreadStateOpen {
		reason := "thread_closed"
		if w.ThreadState == domain.ThreadStateArchived {
			reason = "thread_archived"
		}
		ok, err := s.stores.Wakeups.StopWakeup(txCtx, w.ID, string(domain.WakeupStateStopped), reason, now)
		if err != nil {
			return dueWakeupOutcome{}, err
		}
		if ok {
			return dueWakeupOutcome{totalDelta: 1}, nil
		}
		return dueWakeupOutcome{}, nil
	}
	recipients, err := s.stores.Wakeups.CountWakeupRecipients(txCtx, w.ThreadID)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	if recipients == 0 {
		return s.stopWakeupWithoutRecipients(txCtx, w, now)
	}
	return s.fireDueWakeup(txCtx, w, recipients, now)
}

// stopWakeupWithoutRecipients stops a due wakeup with no recipients left.
func (s *Service) stopWakeupWithoutRecipients(txCtx context.Context, w workerports.WakeupRow, now time.Time) (dueWakeupOutcome, error) {
	const reason = "missing_recipient"
	ok, err := s.stores.Wakeups.StopWakeup(txCtx, w.ID, string(domain.WakeupStateStopped), reason, now)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	if !ok {
		return dueWakeupOutcome{}, nil
	}
	wakeEvent, evData, err := domain.EncodeEventFields(domain.WakeEvent{
		HasNumber: true, Number: w.Number, Reason: reason, What: domain.WakeWhatStop,
	})
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	content := fmt.Sprintf("Wake-up #%d stopped (no recipients left to deliver to).", w.Number)
	if _, _, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, w.ThreadID, content, wakeEvent, evData, nil, nil, now); err != nil {
		return dueWakeupOutcome{}, err
	}
	return dueWakeupOutcome{
		totalDelta: 1,
		event: &pendingThreadEvent{
			ThreadID:  w.ThreadID,
			EventType: "wakeup.stopped",
			Payload: map[string]any{
				"thread_id": w.ThreadID,
				"wakeup_id": w.ID,
				"number":    w.Number,
				"reason":    reason,
			},
		},
	}, nil
}

// fireDueWakeup delivers one due wakeup occurrence and reschedules or ends it.
func (s *Service) fireDueWakeup(txCtx context.Context, w workerports.WakeupRow, recipients int, now time.Time) (dueWakeupOutcome, error) {
	nextFire := computeNextWakeupFire(w, now, s.cfg.Location)
	newState := domain.WakeupStateActive
	endReason := ""
	if nextFire == nil {
		newState = domain.WakeupStateDone
		endReason = "completed"
	}
	occurrence := domain.WakeEvent{
		Actor:       domain.AgentEventActor(w.SetByHandle),
		DeliveredTo: &recipients,
		HasNumber:   true,
		Number:      w.Number,
		Text:        w.Body,
		What:        domain.WakeWhatOccurrence,
	}
	if nextFire != nil {
		occurrence.NextFireAt = nextFire.UTC().Format(time.RFC3339)
	}
	wakeEvent, evBytes, err := domain.EncodeEventFields(occurrence)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	content := fmt.Sprintf("Wake-up #%d (set by %s): %s", w.Number, w.SetByHandle, w.Body)
	msgID, inserted, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, w.ThreadID, content, wakeEvent, evBytes, nil, nil, now)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	if !inserted {
		return dueWakeupOutcome{}, nil
	}
	if err := s.stores.Wakeups.MarkWakeupFired(txCtx, w.ID, msgID, recipients, nextFire, string(newState), endReason, now); err != nil {
		return dueWakeupOutcome{}, err
	}
	return dueWakeupOutcome{
		totalDelta:    1,
		firedThreadID: w.ThreadID,
		event: &pendingThreadEvent{
			ThreadID:  w.ThreadID,
			EventType: "message.created",
			Payload: map[string]any{
				"thread_id":  w.ThreadID,
				"message_id": msgID,
				"wakeup_id":  w.ID,
				"number":     w.Number,
				"state":      newState,
				"event":      "wake",
			},
		},
	}, nil
}

// wakeHibernatedThreadsOnWakeups wakes hibernated handoffs on fired threads.
func (s *Service) wakeHibernatedThreadsOnWakeups(ctx context.Context, firedThreadIDs []int64) {
	if s.warmHibernate == nil || len(firedThreadIDs) == 0 {
		return
	}
	seenThreads := make(map[int64]struct{}, len(firedThreadIDs))
	for _, tid := range firedThreadIDs {
		if _, dup := seenThreads[tid]; dup {
			continue
		}
		seenThreads[tid] = struct{}{}
		if _, wakeErr := s.warmHibernate.WakeHibernatedHandoffsForThread(ctx, tid, nil); wakeErr != nil {
			s.logger.Warn("wake hibernated handoffs on scheduled wakeup failed",
				slog.Int64("thread_id", tid),
				slog.String("error", wakeErr.Error()),
			)
		}
	}
}

func computeNextWakeupFire(w workerports.WakeupRow, now time.Time, loc *time.Location) *time.Time {
	return domain.ComputeNextWakeupFire(w.FirstFireAt, w.IntervalSeconds, w.Days, w.EndsAt, now, loc)
}

// --- 2. Gateways Loop ---

// RunGatewaysTick posts pre-expiry warnings and expiry closing lines for
// external guest gateways and publishes EventBus notifications.
func (s *Service) RunGatewaysTick(ctx context.Context) (int, error) {
	var (
		count  int
		events []pendingThreadEvent
	)
	now := s.clock.Now().UTC()
	horizon := now.Add(61 * time.Minute)
	since := now.Add(-24 * time.Hour)

	acquired, err := s.withTickLock(ctx, "gateways", lockKeyGateways, func(lockCtx context.Context) error {
		rows, err := s.stores.Gateways.ListGatewaysToWatch(lockCtx, horizon, since)
		if err != nil {
			return err
		}
		for _, gw := range rows {
			delta, event, err := s.processGatewayRow(lockCtx, gw, now)
			if err != nil {
				return err
			}
			count += delta
			if event != nil {
				events = append(events, *event)
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, events, now)
	return count, nil
}

// processGatewayRow posts the expiry or expiring-soon notice for one gateway.
func (s *Service) processGatewayRow(ctx context.Context, gw workerports.GatewayRow, now time.Time) (int, *pendingThreadEvent, error) {
	remaining := gw.ExpiresAt.Sub(now)
	deadlineStr := gw.ExpiresAt.UTC().Format(time.RFC3339)
	if remaining <= 0 {
		return s.expireGatewayRow(ctx, gw, deadlineStr, now)
	}
	if gw.ActivatedAt != nil && remaining <= gatewayNoticeWindow(gw.CreatedAt, gw.ExpiresAt) {
		return s.warnGatewayRow(ctx, gw, remaining, deadlineStr, now)
	}
	return 0, nil, nil
}

// expireGatewayRow posts the expired closing line for one gateway.
func (s *Service) expireGatewayRow(ctx context.Context, gw workerports.GatewayRow, deadlineStr string, now time.Time) (int, *pendingThreadEvent, error) {
	posted, err := s.stores.Gateways.GatewayNoticeAlreadyPosted(ctx, gw.ThreadID, gw.ID, "expired", gw.ExpiresAt)
	if err != nil {
		return 0, nil, err
	}
	if posted {
		return 0, nil, nil
	}
	neverJoined := gw.ActivatedAt == nil
	removeEvent, evData, err := domain.EncodeEventFields(domain.RemovedEvent{
		Actor: domain.EventActor{Kind: domain.EventActorGateway, Name: gw.Name},
		Cause: domain.RemoveCauseGateway,
		Gateway: &domain.GatewayEventDetail{
			Deadline: deadlineStr, GatewayID: gw.ID, NeverJoined: &neverJoined, Step: domain.GatewayStepExpired,
		},
		Removed: gw.Name,
	})
	if err != nil {
		return 0, nil, err
	}
	content := fmt.Sprintf("Guest gateway %q expired.", gw.Name)
	if gw.ActivatedAt == nil {
		content = fmt.Sprintf("Guest gateway %q expired before the guest joined.", gw.Name)
	}
	var msgID int64
	var inserted bool
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		msgID, inserted, txErr = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, gw.ThreadID, content, removeEvent, evData, &gw.AgentID, nil, now)
		return txErr
	})
	if err != nil {
		return 0, nil, err
	}
	if !inserted {
		return 0, nil, nil
	}
	return 1, &pendingThreadEvent{
		ThreadID:  gw.ThreadID,
		EventType: "gateway.expired",
		Payload: map[string]any{
			"thread_id":  gw.ThreadID,
			"gateway_id": gw.ID,
			"message_id": msgID,
			"state":      "expired",
		},
	}, nil
}

// warnGatewayRow posts the expiring-soon warning for one gateway.
func (s *Service) warnGatewayRow(ctx context.Context, gw workerports.GatewayRow, remaining time.Duration, deadlineStr string, now time.Time) (int, *pendingThreadEvent, error) {
	posted, err := s.stores.Gateways.GatewayNoticeAlreadyPosted(ctx, gw.ThreadID, gw.ID, "soon", gw.ExpiresAt)
	if err != nil {
		return 0, nil, err
	}
	if posted {
		return 0, nil, nil
	}
	mins := max(1, int(math.Round(remaining.Minutes())))
	soonEvent, evData, err := domain.EncodeEventFields(domain.GatewaySoonEvent(gw.ID, gw.Name, deadlineStr, mins))
	if err != nil {
		return 0, nil, err
	}
	content := fmt.Sprintf("Guest gateway %q expires in %d min.", gw.Name, mins)
	var msgID int64
	var inserted bool
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		msgID, inserted, txErr = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, gw.ThreadID, content, soonEvent, evData, &gw.AgentID, nil, now)
		return txErr
	})
	if err != nil {
		return 0, nil, err
	}
	if !inserted {
		return 0, nil, nil
	}
	return 1, &pendingThreadEvent{
		ThreadID:  gw.ThreadID,
		EventType: "gateway.expiring_soon",
		Payload: map[string]any{
			"thread_id":  gw.ThreadID,
			"gateway_id": gw.ID,
			"message_id": msgID,
		},
	}, nil
}

func gatewayNoticeWindow(createdAt, expiresAt time.Time) time.Duration {
	if expiresAt.Sub(createdAt) >= 4*time.Hour {
		return time.Hour
	}
	return 15 * time.Minute
}

// --- 3. Secrets Loop ---

// RunSecretsTick erases secret_plaintexts whose 24 h deadline has passed, whose
// parent message was deleted, or whose recipients have all received or ended.
func (s *Service) RunSecretsTick(ctx context.Context) (int, error) {
	var count int
	now := s.clock.Now().UTC()

	acquired, err := s.withTickLock(ctx, "secrets", lockKeySecrets, func(lockCtx context.Context) error {
		candidates, err := s.stores.Secrets.ListPendingSecrets(lockCtx)
		if err != nil {
			return err
		}
		for _, c := range candidates {
			reason := secretEraseReason(c, now)
			if reason == "" {
				continue
			}
			var erased bool
			err := s.tx.WithinTx(lockCtx, func(txCtx context.Context) error {
				var txErr error
				erased, txErr = s.stores.Secrets.EraseSecret(txCtx, c.ID, reason, now)
				return txErr
			})
			if err != nil {
				return err
			}
			if erased {
				count++
			}
		}
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}
	return count, nil
}

func secretEraseReason(c workerports.SecretCandidate, now time.Time) string {
	if c.MessageDeleted {
		return "message_deleted"
	}
	if !c.ExpiresAt.After(now) {
		return "timeout"
	}
	if c.TotalCount > 0 && c.ReceivedCount >= c.TotalCount {
		return "delivered"
	}
	if c.TotalCount > 0 && c.OpenPending == 0 {
		return "sessions_closed"
	}
	return ""
}

// --- 4. Credit Failover Loop ---
