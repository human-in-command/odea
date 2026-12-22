package worker

// Worker sweeper tick: permissions, freshness, idle sessions and orphan actions.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

// --- 8. Periodic Sweeper ---

// RunSweeperTick executes one full periodic sweeper pass:
// thread freshness, idle session expiry, orphan action expiry, handoff
// timeouts and gentle ends, pending invitation expiry, availability expiry,
// and retention purges.
func (s *Service) RunSweeperTick(ctx context.Context) (int, error) {
	var (
		effects          int
		threadEvents     []pendingThreadEvent
		machineEvents    []pendingMachineEvent
		sweptPermissions []workerports.SweptPermissionRequest
	)
	now := s.clock.Now().UTC()

	acquired, err := s.withTickLock(ctx, "sweeper", lockKeySweeper, func(lockCtx context.Context) error {
		s.purgeExpiredState(lockCtx)

		// 1. Thread freshness: cold-close stale open threads, archive old closed threads.
		n, te, err := s.sweepThreadFreshness(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		threadEvents = append(threadEvents, te...)

		// 1b. Close open threads whose agents are all gone.
		n, te, err = s.sweepThreadsWithoutAgent(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		threadEvents = append(threadEvents, te...)

		// 2. Expire idle sessions and remove them cleanly from threads.
		n, te, err = s.sweepIdleSessions(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		threadEvents = append(threadEvents, te...)

		// 3. Expire orphan actions (requested/in_progress past timeout).
		n, te, err = s.sweepOrphanActions(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		threadEvents = append(threadEvents, te...)

		// 3b. Cancel open manual compaction actions whose target session has ended.
		cancelledCompactions, cErr := s.stores.Cleanup.CancelCompactionsOfEndedSessions(lockCtx, now)
		if cErr != nil {
			return cErr
		}
		effects += len(cancelledCompactions)

		// 4. Expire timed-out handoffs and complete pending gentle ends.
		n, me, err := s.sweepHandoffs(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		machineEvents = append(machineEvents, me...)

		// 5. Expire overdue pending invitations.
		n, te, err = s.sweepPendingInvitations(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		threadEvents = append(threadEvents, te...)

		// 6. Expire overdue team availabilities.
		n, te, err = s.sweepExpiredAvailabilities(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		threadEvents = append(threadEvents, te...)

		// 7. Retention purges (activity_minutes > 7d, auth_refusals & ui_logins > 90d).
		// 8. Archive unattached carrier=false attachments older than 24h (never delete).
		archivedEffects, err := s.runSweeperRetention(lockCtx, now)
		if err != nil {
			return err
		}
		effects += archivedEffects

		// 9. Close permission wait cards and permission requests that can no
		// longer be answered (ended session, passed deadline).
		n, swept, err := s.sweepPermissions(lockCtx, now)
		if err != nil {
			return err
		}
		effects += n
		sweptPermissions = append(sweptPermissions, swept...)
		return nil
	})
	if err != nil || !acquired {
		return 0, err
	}

	s.publishThreadEvents(ctx, threadEvents, now)
	s.publishMachineEvents(ctx, machineEvents, now)
	s.publishSweptPermissions(ctx, sweptPermissions, now)
	return effects, nil
}

// purgeExpiredState removes expired volatile entries. A failure is logged here
// and not returned, so the other sweeper tasks still run.
func (s *Service) purgeExpiredState(ctx context.Context) {
	if s.ephemeral == nil {
		return
	}
	purged, err := s.ephemeral.SweepExpired(ctx)
	if err != nil {
		s.logger.Error("sweeper failed to purge expired volatile state", slog.Any("error", err))
		return
	}
	if purged > 0 {
		s.logger.Info("sweeper purged expired volatile state", slog.Int64("count", purged))
	}
}

// runSweeperRetention purges expired records and archives old unattached
// attachments, returning the archived-attachment effect count.
func (s *Service) runSweeperRetention(ctx context.Context, now time.Time) (int, error) {
	actCutoff := now.AddDate(0, 0, -s.cfg.ActivityRetentionDays)
	authCutoff := now.AddDate(0, 0, -s.cfg.AuthRetentionDays)
	loadCutoff := now.AddDate(0, 0, -s.cfg.LoadRetentionDays)
	purged, err := s.stores.Cleanup.PurgeOldRecords(ctx, actCutoff, authCutoff, loadCutoff, s.cfg.PurgeMaxRows)
	if err != nil {
		return 0, err
	}
	if purged.ActivityMinutes > 0 || purged.AuthRefusals > 0 || purged.UILogins > 0 ||
		purged.ConductEvents > 0 || purged.WriteRefusals > 0 || purged.CommandUsage > 0 || purged.MachineLoad > 0 {
		s.logger.Info("sweeper purged expired records",
			slog.Int64("activity_minutes", purged.ActivityMinutes),
			slog.Int64("auth_refusals", purged.AuthRefusals),
			slog.Int64("ui_logins", purged.UILogins),
			slog.Int64("conduct_events", purged.ConductEvents),
			slog.Int64("write_refusals", purged.WriteRefusals),
			slog.Int64("command_usage", purged.CommandUsage),
			slog.Int64("machine_load", purged.MachineLoad),
		)
	}
	attCutoff := now.Add(-24 * time.Hour)
	archivedAtts, err := s.stores.Cleanup.ArchiveUnattachedAttachments(ctx, attCutoff, now)
	if err != nil {
		return 0, err
	}
	if archivedAtts > 0 {
		s.logger.Info("sweeper archived unattached attachments", slog.Int64("count", archivedAtts))
		return int(archivedAtts), nil
	}
	return 0, nil
}

// sweepPermissions closes the permission wait cards of ended sessions and the
// open permission requests whose session ended or whose deadline passed.
func (s *Service) sweepPermissions(ctx context.Context, now time.Time) (int, []workerports.SweptPermissionRequest, error) {
	var (
		count int
		reqs  []workerports.SweptPermissionRequest
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		cards, err := s.stores.Cleanup.ClosePermissionWaitsOfEndedSessions(txCtx, now)
		if err != nil {
			return err
		}
		count += len(cards)
		reqs, err = s.stores.Cleanup.SweepPermissionRequests(txCtx, now)
		if err != nil {
			return err
		}
		count += len(reqs)
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return count, reqs, nil
}

func (s *Service) publishSweptPermissions(ctx context.Context, swept []workerports.SweptPermissionRequest, now time.Time) {
	if s.bus == nil {
		return
	}
	for _, sw := range swept {
		// The payload holds strings only: it cannot fail to encode.
		ev, _ := ports.NewEvent(domain.LivePermissionClosed{RequestID: sw.RequestID, State: sw.State}, "", now)
		_ = s.bus.Publish(ctx, orchestrationapp.PermissionChannel(sw.RequestID), ev)
	}
}

// SweepThreadFreshness closes stale open threads and archives old closed threads.
func (s *Service) SweepThreadFreshness(ctx context.Context, now time.Time) (int, error) {
	n, _, err := s.sweepThreadFreshness(ctx, now)
	return n, err
}

func (s *Service) sweepThreadFreshness(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	var (
		count  int
		events []pendingThreadEvent
	)
	coldCutoff := now.Add(-s.cfg.ColdCloseAfter)
	staleThreads, err := s.stores.ThreadFreshness.ListThreadsDueForColdClose(ctx, coldCutoff)
	if err != nil {
		return 0, nil, err
	}
	for _, th := range staleThreads {
		var closed bool
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			ok, err := s.stores.ThreadFreshness.ColdCloseThread(txCtx, th.ID, coldCutoff, now)
			if err != nil || !ok {
				return err
			}
			closed = true
			coldEvent, evData, err := domain.EncodeEventFields(domain.ClosedColdEvent{
				Days: int(s.cfg.ColdCloseAfter.Hours() / 24), HasDays: true, Reason: "cold", ThreadID: th.ID,
			})
			if err != nil {
				return err
			}
			_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, th.ID, "Thread closed automatically after inactivity.", coldEvent, evData, nil, nil, now)
			return err
		})
		if err != nil {
			return count, events, err
		}
		if closed {
			count++
			events = append(events, pendingThreadEvent{
				ThreadID: th.ID,
				Event: domain.LiveThreadClosedCold{
					Reason:   "cold",
					State:    domain.ThreadStateClosed,
					ThreadID: th.ID,
				},
			})
		}
	}

	archiveCutoff := now.Add(-s.cfg.ArchiveAfter)
	oldClosed, err := s.stores.ThreadFreshness.ListThreadsDueForArchive(ctx, archiveCutoff)
	if err != nil {
		return count, events, err
	}
	for _, th := range oldClosed {
		var archived bool
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var txErr error
			archived, txErr = s.stores.ThreadFreshness.ArchiveThread(txCtx, th.ID, now)
			return txErr
		})
		if err != nil {
			return count, events, err
		}
		if archived {
			count++
		}
	}
	return count, events, nil
}

func (s *Service) sweepIdleSessions(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	defaultCutoff := now.Add(-s.cfg.SessionExpireAfter)
	byAdapter := make(map[string]time.Time, len(s.cfg.SessionExpireByAdapter))
	for adapter, dur := range s.cfg.SessionExpireByAdapter {
		if dur > 0 {
			byAdapter[adapter] = now.Add(-dur)
		}
	}

	var (
		expired []workerports.ExpiredSession
		events  []pendingThreadEvent
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		expired, txErr = s.stores.SessionExpiry.ExpireIdleSessions(txCtx, defaultCutoff, byAdapter, now)
		if txErr != nil {
			return txErr
		}
		for _, sess := range expired {
			tids, err := s.stores.SessionExpiry.RemoveExpiredSessionFromThreads(txCtx, sess, now)
			if err != nil {
				return err
			}
			for _, tid := range tids {
				events = append(events, pendingThreadEvent{
					ThreadID: tid,
					Event: domain.LiveSessionExpired{
						SessionID: sess.SessionID,
						ThreadID:  tid,
					},
				})
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return len(expired), events, nil
}

func (s *Service) sweepOrphanActions(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	openActions, err := s.stores.Actions.ListOpenActions(ctx)
	if err != nil {
		return 0, nil, err
	}
	var (
		count  int
		events []pendingThreadEvent
	)
	for _, act := range openActions {
		// Manual compaction actions are human-driven ("type /compact") and
		// stay open until observed/closed or cancelled on session end.
		if isCompactActionType(act.Type) {
			continue
		}
		reason := s.orphanActionExpiryReason(act, now)
		if reason == "" {
			continue
		}
		resPayload, _ := json.Marshal(expiredActionResult{
			Detail: reason, Expired: true, PreviousState: act.State, Status: "expired",
		})
		failed, err := s.failOrphanAction(ctx, act, reason, resPayload, now)
		if err != nil {
			return count, events, err
		}
		if failed {
			count++
			if act.OriginThreadID != nil {
				events = append(events, pendingThreadEvent{
					ThreadID: *act.OriginThreadID,
					Event: domain.LiveActionFailed{
						ActionID: act.ID,
						State:    domain.ActionStateFailed,
						ThreadID: *act.OriginThreadID,
						Type:     act.Type,
					},
				})
			}
		}
	}
	return count, events, nil
}

// expiredActionResult is the result stored on an action that expired.
type expiredActionResult struct {
	Detail        string `json:"detail"`
	Expired       bool   `json:"expired"`
	PreviousState string `json:"previous_state"`
	Status        string `json:"status"`
}

// orphanActionExpiryReason returns the expiry reason for an orphan action
// past its requested/in-progress timeout, or "" when not expired.
func (s *Service) orphanActionExpiryReason(act workerports.OrphanAction, now time.Time) string {
	switch act.State {
	case domain.ActionStateRequested:
		if now.Sub(act.RequestedAt) >= s.cfg.OrphanRequestedTimeout {
			return fmt.Sprintf("Action was not picked up by %s within %s.", fallbackMachine(act.MachineName), s.cfg.OrphanRequestedTimeout)
		}
	case domain.ActionStateInProgress:
		if now.Sub(act.RequestedAt) >= s.cfg.OrphanInProgressTimeout {
			return fmt.Sprintf("Action timed out in progress on %s after %s.", fallbackMachine(act.MachineName), s.cfg.OrphanInProgressTimeout)
		}
	}
	return ""
}

// failOrphanAction fails one orphan action and posts its failure side effects.
func (s *Service) failOrphanAction(ctx context.Context, act workerports.OrphanAction, reason string, resPayload []byte, now time.Time) (bool, error) {
	var failed bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		ok, err := s.stores.Actions.FailOrphanAction(txCtx, act.ID, act.State, resPayload, now)
		if err != nil || !ok {
			return err
		}
		failed = true
		if isLaunchActionType(act.Type) {
			return s.settleOrphanLaunch(txCtx, act, reason, now)
		}
		if domain.IsTerminateActionType(act.Type) {
			return s.settleOrphanTerminate(txCtx, act, reason, now)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return failed, nil
}

// settleOrphanLaunch reports a failed orphan launch and abandons its handoff.
func (s *Service) settleOrphanLaunch(ctx context.Context, act workerports.OrphanAction, reason string, now time.Time) error {
	if act.OriginThreadID != nil {
		failEvent, evData, err := domain.EncodeEventFields(domain.LaunchFailedEvent{
			Action: act.ID, Reason: reason, State: domain.LaunchFailureStateFailed,
		})
		if err != nil {
			return err
		}
		content := fmt.Sprintf("Session launch failed (action #%d): %s", act.ID, reason)
		if _, _, err := s.stores.ThreadOutputs.InsertSystemMessage(ctx, *act.OriginThreadID, content, failEvent, evData, nil, nil, now); err != nil {
			return err
		}
	}
	_, _, err := s.stores.HandoffActionSweep.AbandonHandoffByLaunchAction(ctx, act.ID, "Successor launch expired: "+reason, now)
	return err
}

// settleOrphanTerminate marks the handoff end failed and reports the failed termination.
func (s *Service) settleOrphanTerminate(ctx context.Context, act workerports.OrphanAction, reason string, now time.Time) error {
	if err := s.stores.HandoffActionSweep.MarkHandoffEndFailedByAction(ctx, act.ID); err != nil {
		return err
	}
	if act.OriginThreadID == nil {
		return nil
	}
	endEvent, evData, err := domain.EncodeEventFields(domain.OrphanEndFailedEvent(act.ID, reason))
	if err != nil {
		return err
	}
	content := fmt.Sprintf("Session termination failed (action #%d): %s", act.ID, reason)
	_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(ctx, *act.OriginThreadID, content, endEvent, evData, nil, nil, now)
	return err
}

func isLaunchActionType(t string) bool {
	return t == "odea/host.session.spawn" || t == "launch"
}

func isCompactActionType(t string) bool {
	return t == domain.ActionTypeSessionCompact || t == "compact" || t == "compacter"
}

func fallbackMachine(name string) string {
	if strings.TrimSpace(name) == "" {
		return "unknown host"
	}
	return name
}

// RunStuckSessionsTick evaluates stuck-agent conditions under an advisory lock.
func (s *Service) RunStuckSessionsTick(ctx context.Context) (int, error) {
	if s == nil || s.stuck == nil {
		return 0, nil
	}
	var count int
	acquired, err := s.withTickLock(ctx, "stuck_sessions", lockKeyStuckSessions, func(lockCtx context.Context) error {
		n, evalErr := s.stuck.Evaluate(lockCtx)
		count = n
		return evalErr
	})
	if err != nil || !acquired {
		return 0, err
	}
	return count, nil
}
