package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

func (s *Service) RunHandoffEndsTick(ctx context.Context) (int, error) {
	if s.stores.HandoffSweep == nil {
		return 0, nil
	}
	var (
		effects       int
		machineEvents []pendingMachineEvent
	)
	now := s.clock.Now().UTC()
	acquired, err := s.withTickLock(ctx, "handoff_ends", lockKeyHandoffEnds, func(lockCtx context.Context) error {
		finished, events, sweepErr := s.finishPendingHandoffEnds(lockCtx, now)
		effects = finished
		machineEvents = events
		return sweepErr
	})
	if err != nil || !acquired {
		return 0, err
	}
	s.publishMachineEvents(ctx, machineEvents, now)
	return effects, nil
}

func (s *Service) SweepHandoffs(ctx context.Context, now time.Time) (int, error) {
	n, _, err := s.sweepHandoffs(ctx, now)
	return n, err
}

func (s *Service) sweepHandoffs(ctx context.Context, now time.Time) (int, []pendingMachineEvent, error) {
	// Handoff-note reminders run before overdue abandonment so the 90s idle
	// fallback (and its one-time due_at grace) can still save a handoff
	// whose deadline is about to expire.
	reminded := s.sweepHandoffNoteReminders(ctx)
	count, err := s.abandonOverdueActiveHandoffs(ctx, now)
	count += reminded
	if err != nil {
		return count, nil, err
	}
	finished, machineEvents, err := s.finishPendingHandoffEnds(ctx, now)
	count += finished
	if err != nil {
		return count, machineEvents, err
	}
	return count, machineEvents, nil
}

// A failure is logged and retried next tick; it never blocks the overdue sweep that follows.
func (s *Service) sweepHandoffNoteReminders(ctx context.Context) int {
	if s.handoffNoteReminder == nil {
		return 0
	}
	n, err := s.handoffNoteReminder.SweepHandoffNoteReminders(ctx)
	if err != nil {
		s.logger.Warn("handoff note reminder sweep failed",
			slog.Int("sent", n),
			slog.String("error", err.Error()),
		)
		return n
	}
	return n
}

func (s *Service) abandonOverdueActiveHandoffs(ctx context.Context, now time.Time) (int, error) {
	activeHandoffs, err := s.stores.HandoffSweep.ListActiveHandoffs(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, h := range activeHandoffs {
		reason, cause, silent, skip, rescued := s.activeHandoffAbandonDecision(ctx, h, now)
		if skip {
			if rescued {
				count++
			}
			continue
		}
		if reason == "" {
			continue
		}
		abandoned, err := s.abandonActiveHandoff(ctx, h, cause, reason, silent, now)
		if err != nil {
			return count, err
		}
		if abandoned {
			count++
		}
	}
	return count, nil
}

func (s *Service) activeHandoffAbandonDecision(ctx context.Context, h workerports.ActiveHandoff, now time.Time) (reason string, cause domain.HandoffAbandonCause, silent, skip, rescued bool) {
	if h.State == domain.HandoffStateNote && h.NoteDeposited {
		if h.SessionEnded && !domain.HandoffSurvivesSessionEnd(h.SessionEndReason) {
			return "Session ended before launching its successor.", domain.HandoffAbandonSessionEnded, true, false, false
		}
		// A deposited note waiting for owner pace or seat levels stays alive,
		// including after an involuntary stop of the outgoing session (#1860, #2412).
		return "", "", false, false, false
	}
	if h.State == domain.HandoffStateNote && h.SessionEnded {
		// The session is already closed without a note: silently cancel without
		// notifying the operator that it "remains in place".
		return "Session ended before depositing its handoff note.", domain.HandoffAbandonSessionEnded, true, false, false
	}
	if h.DueAt != nil && !h.DueAt.After(now) {
		if h.State == domain.HandoffStateNote {
			// A relay handoff still waiting for its note on an open session is rescued by a
			// no-note emergency successor; only hibernate or a refused rescue abandons it.
			if handled, rescued := s.tryRescueExpiredHandoff(ctx, h, now); handled {
				return "", "", false, true, rescued
			}
			return "Handoff note deadline expired.", domain.HandoffAbandonNoteExpired, false, false, false
		}
		return "Successor session declaration deadline expired.", domain.HandoffAbandonSuccessorNotDeclared, false, false, false
	}
	if h.State == domain.HandoffStateLaunch && (h.ActionState == domain.ActionStateFailed || h.ActionState == domain.ActionStateRejected || h.ActionState == domain.ActionStateCancelled) {
		if h.ActionState == domain.ActionStateRejected {
			if handled, acted := s.tryRetryRejectedHandoff(ctx, h); handled {
				return "", "", false, true, acted
			}
		}
		return launchActionAbandonReason(h), domain.LaunchAbandonCause(h.ActionState), false, false, false
	}
	if domain.LaunchCompletedWithoutSession(h.ActionState, h.ActionResult) {
		// A finished launch that declared no successor session left the
		// relay with nothing to wait for: fail it now, not on its deadline.
		return "Successor launch action completed without declaring a session.", domain.HandoffAbandonSuccessorNotDeclared, false, false, false
	}
	return "", "", false, false, false
}

// launchDetailMaxBytes bounds the connector detail carried into a thread
// message so a long error trace cannot flood the thread.
const launchDetailMaxBytes = 300

func launchActionAbandonReason(h workerports.ActiveHandoff) string {
	id := ""
	if h.ActionID != nil {
		id = fmt.Sprintf(" %d", *h.ActionID)
	}
	detail := boundLaunchDetail(launchActionDetail(h.ActionResult))
	if detail == "" {
		return fmt.Sprintf("Successor launch action%s ended in state %s, no detail was given.", id, h.ActionState)
	}
	return fmt.Sprintf("Successor launch action%s ended in state %s: %s", id, h.ActionState, detail)
}

func launchActionDetail(result []byte) string {
	// Free by nature: the connector's result, where "detail" or "error" may be
	// missing or of any JSON type.
	var ar struct {
		Detail json.RawMessage `json:"detail"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(result, &ar); err != nil {
		return ""
	}
	var text string
	if len(ar.Detail) > 0 && json.Unmarshal(ar.Detail, &text) == nil && text != "" {
		return text
	}
	if len(ar.Error) > 0 && json.Unmarshal(ar.Error, &text) == nil && text != "" {
		return text
	}
	return ""
}

func launchActionReasonCode(result []byte) string {
	var ar struct {
		ReasonCode string `json:"reason_code"`
	}
	if err := json.Unmarshal(result, &ar); err != nil {
		return ""
	}
	return string(apiv3.NormalizeLaunchReasonCode(ar.ReasonCode))
}

func (s *Service) tryRetryRejectedHandoff(ctx context.Context, h workerports.ActiveHandoff) (handled, acted bool) {
	if s.handoffLaunchRetrier == nil || h.ActionID == nil || *h.ActionID <= 0 {
		return false, false
	}
	ok, err := s.handoffLaunchRetrier.RetryRejectedHandoffLaunch(
		ctx, h.ID, *h.ActionID, launchActionReasonCode(h.ActionResult), launchActionAbandonReason(h),
	)
	if err != nil {
		s.logger.Warn("rejected handoff launch fallback failed",
			slog.Int64("handoff_id", h.ID),
			slog.Int64("action_id", *h.ActionID),
			slog.String("error", err.Error()),
		)
		// Never destroy a sleeping hibernation handoff on a transient error (Axiom 7).
		if h.TriggerKind == domain.HandoffTriggerHibernate || errors.Is(err, domain.ErrUnavailable) {
			return true, false
		}
		return false, false
	}
	return ok, ok
}

func boundLaunchDetail(s string) string {
	const mark = "…"
	if len(s) <= launchDetailMaxBytes {
		return s
	}
	cut := launchDetailMaxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + mark
}

func (s *Service) abandonActiveHandoff(ctx context.Context, h workerports.ActiveHandoff, cause domain.HandoffAbandonCause, reason string, silent bool, now time.Time) (bool, error) {
	var abandoned bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if silent {
			ok, err := s.stores.HandoffSweep.SilentlyCancelHandoff(txCtx, h.ID, cause, reason, now)
			if err != nil || !ok {
				return err
			}
			abandoned = true
			return nil
		}
		ok, err := s.stores.HandoffSweep.AbandonHandoff(txCtx, h.ID, cause, reason, now)
		if err != nil || !ok {
			return err
		}
		abandoned = true
		if !h.SessionEnded {
			line := domain.HandoffLineAbandoned(h.ID, reason)
			_, err = s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, h.AgentID, &h.SessionID, nil, domain.BreadcrumbKindSignal, line, nil, now)
		}
		return err
	})
	if err != nil {
		return false, err
	}
	return abandoned, nil
}

func (s *Service) finishPendingHandoffEnds(ctx context.Context, now time.Time) (int, []pendingMachineEvent, error) {
	pendingEnds, err := s.stores.HandoffSweep.ListPendingHandoffEnds(ctx)
	if err != nil {
		return 0, nil, err
	}
	count := 0
	var machineEvents []pendingMachineEvent
	for _, pe := range pendingEnds {
		done, act, err := s.finishPendingHandoffEnd(ctx, pe, now)
		if err != nil {
			return count, machineEvents, err
		}
		if done {
			count++
			if act.ID > 0 {
				machineEvents = append(machineEvents, pendingMachineEvent{
					MachineID: pe.MachineID,
					Event: domain.LiveActionCreated{
						ActionID:  act.ID,
						MachineID: pe.MachineID,
						Type:      act.Type,
					},
				})
			}
		}
	}
	return count, machineEvents, nil
}

func (s *Service) finishPendingHandoffEnd(ctx context.Context, pe workerports.PendingHandoffEnd, now time.Time) (bool, domain.Action, error) {
	if domain.HandoffPendingEndNeedsWait(pe.SessionEnded, pe.LaunchedByAgora, pe.ImmediateEnd, true, pe.WaitEndsAt, s.cfg.HandoffGentleEndMaxWait, now) {
		wait, err := shared.SessionWaitsForGentleEnd(ctx, s.ephemeral, pe.SessionID)
		if err != nil && s.logger != nil {
			s.logger.Warn("handoff gentle end: presence read failed, skipping pass",
				slog.Int64("handoff_id", pe.ID),
				slog.Int64("session_id", pe.SessionID),
				slog.String("error", err.Error()),
			)
		}
		if wait {
			return false, domain.Action{}, nil
		}
	}
	var (
		done bool
		act  domain.Action
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if pe.SessionEnded {
			ok, err := s.stores.HandoffSweep.CompletePendingHandoffEnd(txCtx, pe.ID, "closed", nil)
			done = ok
			return err
		}
		if pe.LaunchedByAgora {
			return s.launchPendingHandoffEnd(txCtx, pe, now, &act, &done)
		}
		ok, err := s.stores.HandoffSweep.CompletePendingHandoffEnd(txCtx, pe.ID, "marked", nil)
		if err != nil || !ok {
			return err
		}
		done = true
		line := domain.HandoffLineRelayed(pe.SuccessorLabel)
		_, err = s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, pe.AgentID, &pe.SessionID, nil, domain.BreadcrumbKindSignal, line, nil, now)
		return err
	})
	if err != nil {
		return false, domain.Action{}, err
	}
	return done, act, nil
}

func (s *Service) launchPendingHandoffEnd(txCtx context.Context, pe workerports.PendingHandoffEnd, now time.Time, act *domain.Action, done *bool) error {
	var spawnActPtr *domain.Action
	spawnAct, spawnErr := s.stores.Actions.FindSpawnActionForSession(txCtx, pe.SessionID, pe.MachineID, pe.SessionKey)
	if spawnErr != nil && !errors.Is(spawnErr, domain.ErrNotFound) {
		return spawnErr
	}
	if spawnErr == nil {
		spawnCopy := spawnAct
		spawnActPtr = &spawnCopy
	}
	built, buildErr := shared.HandoffTerminateAction(shared.HandoffTerminateInput{
		Session: shared.TerminatePayloadInput{
			MachineID:  pe.MachineID,
			SessionID:  pe.SessionID,
			Tool:       domain.InferSessionTool(pe.Adapter, pe.AgentType),
			SessionKey: pe.SessionKey,
			Code:       pe.Code,
			PID:        pe.PID,
			CWD:        pe.CWD,
		},
		HandoffID:          pe.ID,
		Successor:          pe.SuccessorLabel,
		Spawn:              spawnActPtr,
		OriginThreadID:     pe.OriginThreadID,
		InstallationID:     pe.InstallationID,
		RequesterKind:      domain.RequesterKind(pe.RequesterKind),
		RequesterAgentID:   pe.RequesterAgentID,
		RequesterSessionID: pe.RequesterSessionID,
		RequesterHandle:    pe.RequesterHandle,
	}, now)
	if buildErr != nil {
		return buildErr
	}
	var txErr error
	*act, txErr = s.stores.Actions.CreateWorkerAction(txCtx, built)
	if txErr != nil {
		return txErr
	}
	ok, err := s.stores.HandoffSweep.CompletePendingHandoffEnd(txCtx, pe.ID, "terminated", &act.ID)
	*done = ok
	return err
}

// handled: skip the handoff (rescued, or not rescued after losing a race with a note deposit or
// session end, or a failed read still young enough to retry). Not handled: the sweep abandons it
// (hibernate, no rescuer, rescue refused or errored, reads failing too long past the deadline).
func (s *Service) tryRescueExpiredHandoff(ctx context.Context, h workerports.ActiveHandoff, now time.Time) (handled, rescued bool) {
	if h.SessionEnded || h.TriggerKind == domain.HandoffTriggerHibernate || s.handoffRescuer == nil {
		return false, false
	}
	rescued, rErr := s.handoffRescuer.RescueExpiredHandoff(ctx, h.ID)
	if rErr == nil {
		return true, rescued
	}
	if errors.Is(rErr, domain.ErrOutsideLevels) {
		return true, false
	}
	if errors.Is(rErr, domain.ErrUnavailable) && h.DueAt != nil && domain.KeepsUnreadHandoff(*h.DueAt, now) {
		// Bound is age since DueAt (not failure duration): >1h outage abandons on 1 read failure.
		s.logger.Warn("expired handoff rescue: read failed, retrying on the next pass",
			slog.Int64("handoff_id", h.ID),
			slog.String("error", rErr.Error()),
		)
		return true, false
	}
	s.logger.Warn("expired handoff rescue failed, abandoning",
		slog.Int64("handoff_id", h.ID),
		slog.String("error", rErr.Error()),
	)
	return false, false
}

func (s *Service) sweepPendingInvitations(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	due, err := s.stores.AccessExpiry.ListDuePendingInvitations(ctx, now)
	if err != nil {
		return 0, nil, err
	}
	var (
		count  int
		events []pendingThreadEvent
	)
	for _, inv := range due {
		var expired bool
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			ok, err := s.stores.AccessExpiry.ExpirePendingInvitation(txCtx, inv.ID, now)
			if err != nil || !ok {
				return err
			}
			expired = true
			if inv.ThreadState != domain.ThreadStateArchived {
				invEvent, evData, encErr := domain.EncodeEventFields(domain.InvitedEvent{
					Actor:   domain.NamedEventActor(inv.InvitedByKind, inv.InvitedByLabel),
					AgentID: inv.AgentID,
					Cause:   domain.InviteCauseRequested,
					Invitee: inv.AgentHandle,
					Pending: domain.InvitePendingStateExpired,
				})
				if encErr != nil {
					return encErr
				}
				content := fmt.Sprintf("Pending invitation for %s expired without a session.", inv.AgentHandle)
				_, _, err = s.stores.ThreadOutputs.InsertSystemMessage(txCtx, inv.ThreadID, content, invEvent, evData, nil, nil, now)
			}
			return err
		})
		if err != nil {
			return count, events, err
		}
		if expired {
			count++
			events = append(events, pendingThreadEvent{
				ThreadID: inv.ThreadID,
				Event: domain.LiveInvitationExpired{
					InvitationID: inv.ID,
					ThreadID:     inv.ThreadID,
				},
			})
		}
	}
	return count, events, nil
}

func (s *Service) sweepExpiredAvailabilities(ctx context.Context, now time.Time) (int, []pendingThreadEvent, error) {
	expiredRows, err := s.stores.AccessExpiry.ListExpiredAvailabilities(ctx, now)
	if err != nil {
		return 0, nil, err
	}
	var (
		count  int
		events []pendingThreadEvent
	)
	for _, av := range expiredRows {
		var (
			tids []int64
			done bool
		)
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var txErr error
			tids, done, txErr = s.stores.AccessExpiry.ExpireAvailability(txCtx, av, now)
			return txErr
		})
		if err != nil {
			return count, events, err
		}
		if done {
			count++
			for _, tid := range tids {
				events = append(events, pendingThreadEvent{
					ThreadID: tid,
					Event: domain.LiveAvailabilityExpired{
						AvailabilityID: av.ID,
						ThreadID:       tid,
					},
				})
			}
		}
	}
	return count, events, nil
}

func (s *Service) publishThreadEvents(ctx context.Context, events []pendingThreadEvent, at time.Time) {
	if s.bus == nil || len(events) == 0 {
		return
	}
	for _, ev := range events {
		busEvent, err := ports.NewEvent(ev.Event, "", at)
		if err != nil || len(busEvent.Payload) > apiv3.EventPayloadMaxBytes {
			continue
		}
		for _, ch := range s.threadEventChannels(ctx, ev.ThreadID, !ev.SkipMachines) {
			busEvent.Channel = ch
			_ = s.bus.Publish(ctx, ch, busEvent)
		}
	}
}

func (s *Service) threadEventChannels(ctx context.Context, threadID int64, includeMachines bool) []string {
	channels := []string{fmt.Sprintf("thread_%d", threadID)}
	aud, err := s.stores.ThreadOutputs.GetThreadAudience(ctx, threadID)
	if err != nil {
		return channels
	}
	if includeMachines {
		for _, mid := range aud.MachineIDs {
			if mid > 0 {
				channels = append(channels, fmt.Sprintf("machine_%d", mid))
			}
		}
	}
	for _, uid := range aud.UserIDs {
		if uid > 0 {
			channels = append(channels, fmt.Sprintf("user_%d", uid))
		}
	}
	if aud.TeamID != nil && *aud.TeamID > 0 {
		channels = append(channels, fmt.Sprintf("team_%d", *aud.TeamID))
	}
	return channels
}

func (s *Service) publishMachineEvents(ctx context.Context, events []pendingMachineEvent, at time.Time) {
	if s.bus == nil || len(events) == 0 {
		return
	}
	for _, ev := range events {
		if ev.MachineID <= 0 {
			continue
		}
		busEvent, err := ports.NewEvent(ev.Event, "", at)
		if err != nil || len(busEvent.Payload) > apiv3.EventPayloadMaxBytes {
			continue
		}
		channels := []string{
			shared.ActionChannel(ev.MachineID),
			shared.ConnectorChannel(ev.MachineID),
		}
		if ev.DeliveryOnly {
			channels = []string{shared.MachineDeliveryChannel(ev.MachineID)}
		}
		for _, ch := range channels {
			busEvent.Channel = ch
			_ = s.bus.Publish(ctx, ch, busEvent)
		}
	}
}
