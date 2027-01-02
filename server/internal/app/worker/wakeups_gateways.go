package worker

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func (s *Service) RunWakeupsTick(ctx context.Context) (int, error) {
	var (
		total        int
		events       []pendingThreadEvent
		firedTargets []firedWakeupTarget
	)
	now := s.clock.Now().UTC()

	acquired, err := s.withTickLock(ctx, "wakeups", lockKeyWakeups, func(lockCtx context.Context) error {
		stoppedCount, stoppedEvents, err := s.stopWakeupsOnClosedThreads(lockCtx, now)
		if err != nil {
			return err
		}
		total += stoppedCount
		events = append(events, stoppedEvents...)
		firedCount, targets, firedEvents, err := s.processDueWakeups(lockCtx, now)
		if err != nil {
			return err
		}
		total += firedCount
		firedTargets = append(firedTargets, targets...)
		events = append(events, firedEvents...)
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, events, now)
	s.wakeHibernatedThreadsOnWakeups(ctx, firedTargets)
	return total, nil
}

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
				ThreadID: w.ThreadID,
				Event: domain.LiveWakeupStopped{
					Number:   w.Number,
					Reason:   reason,
					ThreadID: w.ThreadID,
					WakeupID: w.ID,
				},
			})
		}
	}
	return total, events, nil
}

type firedWakeupTarget struct {
	ThreadID   int64
	Targeted   bool
	SessionIDs []int64
}

type dueWakeupOutcome struct {
	totalDelta int
	event      *pendingThreadEvent
	fired      *firedWakeupTarget
}

func (s *Service) processDueWakeups(ctx context.Context, now time.Time) (int, []firedWakeupTarget, []pendingThreadEvent, error) {
	var (
		total   int
		targets []firedWakeupTarget
		events  []pendingThreadEvent
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		due, err := s.stores.Wakeups.ClaimDueWakeups(txCtx, now, s.cfg.WakeupBatchLimit)
		if err != nil {
			return err
		}
		for _, w := range due {
			// A savepoint rolls back a partial delivery without releasing the batch locks.
			var outcome dueWakeupOutcome
			var deliveryErr error
			err := s.tx.WithinTx(txCtx, func(wakeupCtx context.Context) error {
				outcome, deliveryErr = s.processDueWakeup(wakeupCtx, w, now)
				return deliveryErr
			})
			if err != nil {
				if deliveryErr == nil || txCtx.Err() != nil {
					return err
				}
				s.logger.Warn("scheduled wakeup failed",
					slog.Int64("wakeup_id", w.ID),
					slog.Int64("thread_id", w.ThreadID),
					slog.String("error", err.Error()),
				)
				continue
			}
			total += outcome.totalDelta
			if outcome.fired != nil {
				targets = append(targets, *outcome.fired)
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
	return total, targets, events, nil
}

func (s *Service) processDueWakeup(txCtx context.Context, row workerports.WakeupRow, now time.Time) (dueWakeupOutcome, error) {
	if row.ThreadState != domain.ThreadStateOpen {
		reason := "thread_closed"
		if row.ThreadState == domain.ThreadStateArchived {
			reason = "thread_archived"
		}
		ok, err := s.stores.Wakeups.StopWakeup(txCtx, row.ID, string(domain.WakeupStateStopped), reason, now)
		if err != nil {
			return dueWakeupOutcome{}, err
		}
		if ok {
			return dueWakeupOutcome{totalDelta: 1}, nil
		}
		return dueWakeupOutcome{}, nil
	}
	rec, err := s.stores.Wakeups.ResolveWakeupRecipients(txCtx, row)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	if len(rec.Targets) == 0 && len(row.TargetSeats) == 0 {
		return s.stopWakeupWithoutRecipients(txCtx, row, now)
	}
	return s.fireDueWakeup(txCtx, row, rec, now)
}

func (s *Service) stopWakeupWithoutRecipients(txCtx context.Context, row workerports.WakeupRow, now time.Time) (dueWakeupOutcome, error) {
	const reason = "missing_recipient"
	ok, err := s.stores.Wakeups.StopWakeup(txCtx, row.ID, string(domain.WakeupStateStopped), reason, now)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	if !ok {
		return dueWakeupOutcome{}, nil
	}
	wakeEvent, evData, err := domain.EncodeEventFields(domain.WakeEvent{
		HasNumber: true, Number: row.Number, Reason: reason, What: domain.WakeWhatStop,
	})
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	content := fmt.Sprintf("Wake-up #%d stopped (no recipients left to deliver to).", row.Number)
	if _, _, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, row.ThreadID, content, wakeEvent, evData, nil, nil, now); err != nil {
		return dueWakeupOutcome{}, err
	}
	return dueWakeupOutcome{
		totalDelta: 1,
		event: &pendingThreadEvent{
			ThreadID: row.ThreadID,
			Event: domain.LiveWakeupStopped{
				Number:   row.Number,
				Reason:   reason,
				ThreadID: row.ThreadID,
				WakeupID: row.ID,
			},
		},
	}, nil
}

func (s *Service) fireDueWakeup(txCtx context.Context, row workerports.WakeupRow, rec workerports.WakeupRecipients, now time.Time) (dueWakeupOutcome, error) {
	recipients := len(rec.Targets)
	nextFire := computeNextWakeupFire(row, now, s.cfg.Location)
	newState := domain.WakeupStateActive
	endReason := ""
	if nextFire == nil {
		newState = domain.WakeupStateDone
		endReason = "completed"
	}
	setter, setBy := domain.SystemEventActor(), ""
	if row.SetByHandle != "" {
		setter, setBy = domain.AgentEventActor(row.SetByHandle), fmt.Sprintf(" (set by %s)", row.SetByHandle)
	}
	sessionIDs, lineageIDs := splitRecipientTargets(rec.Targets)
	occurrence := domain.WakeEvent{
		Actor:       setter,
		DeliveredTo: &recipients,
		EmptySeats:  rec.EmptySeats,
		HasNumber:   true,
		Number:      row.Number,
		Seats:       row.TargetSeats,
		Self:        row.TargetLineageID != nil,
		Text:        row.Body,
		What:        domain.WakeWhatOccurrence,
	}
	if nextFire != nil {
		occurrence.NextFireAt = nextFire.UTC().Format(time.RFC3339)
	}
	var targetLineages []int64
	if rec.Targeted {
		targetLineages = lineageIDs
	}
	wakeEvent, evBytes, err := domain.EncodeStoredWake(occurrence, targetLineages)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	content := fmt.Sprintf("Wake-up #%d%s: %s", row.Number, setBy, row.Body)
	msgID, inserted, err := s.stores.ThreadOutputs.InsertSystemMessage(txCtx, row.ThreadID, content, wakeEvent, evBytes, nil, nil, now)
	if err != nil {
		return dueWakeupOutcome{}, err
	}
	if !inserted {
		return dueWakeupOutcome{}, nil
	}
	if err := s.stores.Wakeups.MarkWakeupFired(txCtx, row.ID, msgID, recipients, nextFire, string(newState), endReason, now); err != nil {
		return dueWakeupOutcome{}, err
	}
	var fired *firedWakeupTarget
	if recipients > 0 {
		fired = &firedWakeupTarget{ThreadID: row.ThreadID, Targeted: rec.Targeted, SessionIDs: sessionIDs}
	}
	return dueWakeupOutcome{
		totalDelta: 1,
		fired:      fired,
		event: &pendingThreadEvent{
			ThreadID:     row.ThreadID,
			SkipMachines: recipients == 0,
			Event: domain.LiveMessagePosted{
				Event:     "wake",
				MessageID: msgID,
				Number:    row.Number,
				State:     newState,
				ThreadID:  row.ThreadID,
				WakeupID:  row.ID,
			},
		},
	}, nil
}

func splitRecipientTargets(targets []workerports.WakeupRecipientTarget) (sessionIDs, lineageIDs []int64) {
	seenLineage := make(map[int64]bool, len(targets))
	for _, t := range targets {
		if t.SessionID > 0 {
			sessionIDs = append(sessionIDs, t.SessionID)
		}
		if t.LineageID > 0 && !seenLineage[t.LineageID] {
			seenLineage[t.LineageID] = true
			lineageIDs = append(lineageIDs, t.LineageID)
		}
	}
	return sessionIDs, lineageIDs
}

func (s *Service) wakeHibernatedThreadsOnWakeups(ctx context.Context, fired []firedWakeupTarget) {
	if s.warmHibernate == nil || len(fired) == 0 {
		return
	}
	seenThreads := make(map[int64]struct{}, len(fired))
	type lineKey struct{ threadID, sessionID int64 }
	seenLines := make(map[lineKey]struct{})
	for _, f := range fired {
		if !f.Targeted {
			if _, dup := seenThreads[f.ThreadID]; dup {
				continue
			}
			seenThreads[f.ThreadID] = struct{}{}
			if _, wakeErr := s.warmHibernate.WakeHibernatedHandoffsForThread(ctx, f.ThreadID, nil); wakeErr != nil {
				s.logger.Warn("wake hibernated handoffs on scheduled wakeup failed",
					slog.Int64("thread_id", f.ThreadID),
					slog.String("error", wakeErr.Error()),
				)
			}
			continue
		}
		for _, sid := range f.SessionIDs {
			key := lineKey{threadID: f.ThreadID, sessionID: sid}
			if _, dup := seenLines[key]; dup {
				continue
			}
			seenLines[key] = struct{}{}
			if _, wakeErr := s.warmHibernate.WakeHibernatedLineOfSession(ctx, f.ThreadID, sid); wakeErr != nil {
				s.logger.Warn("wake targeted hibernated handoff on scheduled wakeup failed",
					slog.Int64("thread_id", f.ThreadID),
					slog.Int64("session_id", sid),
					slog.String("error", wakeErr.Error()),
				)
			}
		}
	}
}

func computeNextWakeupFire(w workerports.WakeupRow, now time.Time, loc *time.Location) *time.Time {
	return domain.ComputeNextWakeupFire(w.FirstFireAt, w.IntervalSeconds, w.Days, w.EndsAt, now, loc)
}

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
		ThreadID: gw.ThreadID,
		Event: domain.LiveGatewayExpired{
			GatewayID: gw.ID,
			MessageID: msgID,
			State:     "expired",
			ThreadID:  gw.ThreadID,
		},
	}, nil
}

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
		ThreadID: gw.ThreadID,
		Event: domain.LiveGatewayExpiringSoon{
			GatewayID: gw.ID,
			MessageID: msgID,
			ThreadID:  gw.ThreadID,
		},
	}, nil
}

func gatewayNoticeWindow(createdAt, expiresAt time.Time) time.Duration {
	if expiresAt.Sub(createdAt) >= 4*time.Hour {
		return time.Hour
	}
	return 15 * time.Minute
}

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
		destroyed, err := s.closeStaleSecretApprovals(lockCtx, now)
		count += destroyed
		if err != nil || s.subscriptionRequests == nil {
			return err
		}
		expired, err := s.subscriptionRequests.ExpireSubscriptionRequests(lockCtx, now)
		count += expired
		return err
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
