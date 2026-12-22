package worker

// Worker sweeper handoffs, invitations, availabilities and event publishing.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

// SweepHandoffs runs the handoff sweep alone and reports how many handoffs it settled.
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

// sweepHandoffNoteReminders sends every due handoff-note reminder through
// the orchestration service. A failure is logged and retried next tick; it
// never blocks the overdue sweep that follows.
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

// abandonOverdueActiveHandoffs abandons overdue or broken active handoffs.
func (s *Service) abandonOverdueActiveHandoffs(ctx context.Context, now time.Time) (int, error) {
	activeHandoffs, err := s.stores.HandoffSweep.ListActiveHandoffs(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, h := range activeHandoffs {
		reason, silent, skip, rescued := s.activeHandoffAbandonDecision(ctx, h, now)
		if skip {
			if rescued {
				count++
			}
			continue
		}
		if reason == "" {
			continue
		}
		abandoned, err := s.abandonActiveHandoff(ctx, h, reason, silent, now)
		if err != nil {
			return count, err
		}
		if abandoned {
			count++
		}
	}
	return count, nil
}

// activeHandoffAbandonDecision decides why an active handoff is abandoned,
// or that the sweep must skip it after a successful rescue attempt.
func (s *Service) activeHandoffAbandonDecision(ctx context.Context, h workerports.ActiveHandoff, now time.Time) (reason string, silent, skip, rescued bool) {
	if h.State == domain.HandoffStateNote && h.SessionEnded {
		// The session is already closed: silently cancel the pending
		// handoff_note handoff without notifying the operator that it
		// "remains in place".
		return "Session ended before depositing its handoff note.", true, false, false
	}
	if h.DueAt != nil && !h.DueAt.After(now) {
		if h.State == domain.HandoffStateNote {
			// Any relay handoff (manual or auto) still waiting for its note on
			// an open session is rescued with a no-note emergency successor
			// instead of being abandoned; only hibernate or a refused rescue
			// falls through to abandonment.
			if handled, rescued := s.tryRescueExpiredHandoff(ctx, h, now); handled {
				return "", false, true, rescued
			}
			return "Handoff note deadline expired.", false, false, false
		}
		return "Successor session declaration deadline expired.", false, false, false
	}
	if h.State == domain.HandoffStateLaunch && (h.ActionState == domain.ActionStateFailed || h.ActionState == domain.ActionStateRejected || h.ActionState == domain.ActionStateCancelled) {
		return launchActionAbandonReason(h), false, false, false
	}
	if domain.LaunchCompletedWithoutSession(h.ActionState, h.ActionResult) {
		// A finished launch that declared no successor session left the
		// relay with nothing to wait for: fail it now, not on its deadline.
		return "Successor launch action completed without declaring a session.", false, false, false
	}
	return "", false, false, false
}

// launchDetailMaxBytes bounds the connector detail carried into a thread
// message so a long error trace cannot flood the thread.
const launchDetailMaxBytes = 300

// launchActionAbandonReason returns a detailed reason for abandoning an active
// handoff whose launch action ended in a failed/ rejected/ cancelled state. It
// extracts the connector's rejection detail from the stored action result and
// includes the action number in the returned message, with or without one.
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

// launchActionDetail extracts the connector's "detail" or "error" text from a
// stored action result. Empty on a missing, null or invalid payload.
func launchActionDetail(result []byte) string {
	// Free by nature: the connector's result, where "detail" or "error" may be
	// missing or of any JSON type.
	var ar map[string]any
	if err := json.Unmarshal(result, &ar); err != nil {
		return ""
	}
	if d, ok := ar["detail"].(string); ok && d != "" {
		return d
	}
	if e, ok := ar["error"].(string); ok && e != "" {
		return e
	}
	return ""
}

// boundLaunchDetail shortens a detail over launchDetailMaxBytes, cutting on a
// rune boundary and marking the cut so the reader knows text was dropped.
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

// abandonActiveHandoff abandons one active handoff in a transaction.
func (s *Service) abandonActiveHandoff(ctx context.Context, h workerports.ActiveHandoff, reason string, silent bool, now time.Time) (bool, error) {
	var abandoned bool
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if silent {
			ok, err := s.stores.HandoffSweep.SilentlyCancelHandoff(txCtx, h.ID, reason, now)
			if err != nil || !ok {
				return err
			}
			abandoned = true
			return nil
		}
		ok, err := s.stores.HandoffSweep.AbandonHandoff(txCtx, h.ID, reason, now)
		if err != nil || !ok {
			return err
		}
		abandoned = true
		if !h.SessionEnded {
			line := fmt.Sprintf("Handoff #%d abandoned: %s", h.ID, reason)
			_, err = s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, h.AgentID, &h.SessionID, nil, domain.BreadcrumbKindSignal, line, nil, now)
		}
		return err
	})
	if err != nil {
		return false, err
	}
	return abandoned, nil
}

// finishPendingHandoffEnds finishes pending gentle ends for completed handoffs.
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

// finishPendingHandoffEnd completes one pending gentle end unless the session
// is still working in its turn.
func (s *Service) finishPendingHandoffEnd(ctx context.Context, pe workerports.PendingHandoffEnd, now time.Time) (bool, domain.Action, error) {
	force := now.Sub(pe.WaitEndsAt) >= s.cfg.HandoffGentleEndMaxWait
	if !pe.SessionEnded && !force && s.ephemeral != nil {
		if pres, err := s.ephemeral.GetPresence(ctx, pe.SessionID); err == nil && pres != nil && pres.InTurn != nil && *pres.InTurn {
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
		line := fmt.Sprintf("Session handed off (handoff #%d completed).", pe.ID)
		_, err = s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, pe.AgentID, &pe.SessionID, nil, domain.BreadcrumbKindSignal, line, nil, now)
		return err
	})
	if err != nil {
		return false, domain.Action{}, err
	}
	return done, act, nil
}

// launchPendingHandoffEnd terminates a launched-by-Agora predecessor and
// completes its pending gentle end as terminated.
func (s *Service) launchPendingHandoffEnd(txCtx context.Context, pe workerports.PendingHandoffEnd, now time.Time, act *domain.Action, done *bool) error {
	var (
		parentActionID *int64
		spawnActPtr    *domain.Action
	)
	if spawnAct, spawnErr := s.stores.Actions.FindSpawnActionForSession(txCtx, pe.SessionID, pe.MachineID, pe.SessionKey); spawnErr == nil {
		pid := spawnAct.ID
		parentActionID = &pid
		spawnCopy := spawnAct
		spawnActPtr = &spawnCopy
	}
	params, pErr := shared.MarshalTerminateActionParams(shared.TerminatePayloadInput{
		MachineID:  pe.MachineID,
		SessionID:  pe.SessionID,
		Tool:       domain.InferSessionTool(pe.Adapter, pe.AgentType),
		SessionKey: pe.SessionKey,
		Code:       pe.Code,
		PID:        pe.PID,
		CWD:        pe.CWD,
		EndReason:  apiv3.SessionEndHandoff,
		HandoffID:  pe.ID,
		SpawnAct:   spawnActPtr,
	})
	if pErr != nil {
		return pErr
	}
	var txErr error
	*act, txErr = s.stores.Actions.CreateWorkerAction(txCtx, domain.Action{
		Type:            domain.ActionTypeSessionTerminate,
		TargetSessionID: &pe.SessionID,
		RequesterKind:   "operator",
		RequesterHandle: "Odea",
		OriginThreadID:  pe.OriginThreadID,
		ParentActionID:  parentActionID,
		Depth:           1,
		State:           domain.ActionStateRequested,
		Parameters:      params,
		RequestedAt:     now,
	})
	if txErr != nil {
		return txErr
	}
	ok, err := s.stores.HandoffSweep.CompletePendingHandoffEnd(txCtx, pe.ID, "terminated", &act.ID)
	*done = ok
	return err
}

// tryRescueExpiredHandoff attempts the no-note emergency rescue of an expired
// handoff_note handoff (manual or auto) on an open session. handled=true means
// the sweep must skip the handoff entirely: rescued=true when the emergency
// successor launch was requested, rescued=false when a concurrent note deposit
// or session end won the race, or when it could not read and the handoff is
// still young enough to retry. handled=false (hibernate, no rescuer wired,
// rescue refused/errored, or reads failing too long after the deadline) means
// the sweep falls back to abandoning the handoff.
func (s *Service) tryRescueExpiredHandoff(ctx context.Context, h workerports.ActiveHandoff, now time.Time) (handled, rescued bool) {
	if h.SessionEnded || h.TriggerKind == domain.HandoffTriggerHibernate || s.handoffRescuer == nil {
		return false, false
	}
	rescued, rErr := s.handoffRescuer.RescueExpiredHandoff(ctx, h.ID)
	if rErr == nil {
		return true, rescued
	}
	if errors.Is(rErr, domain.ErrUnavailable) && h.DueAt != nil && domain.KeepsUnreadHandoff(*h.DueAt, now) {
		// Not a refusal of the rescue: the handoff is kept for the next pass.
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

// --- EventBus Fan-Out Helpers ---

func (s *Service) publishThreadEvents(ctx context.Context, events []pendingThreadEvent, at time.Time) {
	if s.bus == nil || len(events) == 0 {
		return
	}
	for _, ev := range events {
		busEvent, err := ports.NewEvent(ev.Event, "", at)
		if err != nil || len(busEvent.Payload) > apiv3.EventPayloadMaxBytes {
			continue
		}
		for _, ch := range s.threadEventChannels(ctx, ev.ThreadID) {
			busEvent.Channel = ch
			_ = s.bus.Publish(ctx, ch, busEvent)
		}
	}
}

// threadEventChannels returns the thread channel plus its audience channels.
func (s *Service) threadEventChannels(ctx context.Context, threadID int64) []string {
	channels := []string{fmt.Sprintf("thread_%d", threadID)}
	aud, err := s.stores.ThreadOutputs.GetThreadAudience(ctx, threadID)
	if err != nil {
		return channels
	}
	for _, mid := range aud.MachineIDs {
		if mid > 0 {
			channels = append(channels, fmt.Sprintf("machine_%d", mid))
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
			orchestrationapp.ActionChannel(ev.MachineID),
			orchestrationapp.ConnectorChannel(ev.MachineID),
		}
		if ev.DeliveryOnly {
			channels = []string{orchestrationapp.MachineDeliveryChannel(ev.MachineID)}
		}
		for _, ch := range channels {
			busEvent.Channel = ch
			_ = s.bus.Publish(ctx, ch, busEvent)
		}
	}
}
