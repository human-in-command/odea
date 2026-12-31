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

// activeHandoffAbandonDecision decides why an active handoff is abandoned,
// or that the sweep must skip it after a successful rescue attempt.
func (s *Service) activeHandoffAbandonDecision(ctx context.Context, h workerports.ActiveHandoff, now time.Time) (reason string, cause domain.HandoffAbandonCause, silent, skip, rescued bool) {
	if h.State == domain.HandoffStateNote && h.SessionEnded {
		// The session is already closed: silently cancel the pending
		// handoff_note handoff without notifying the operator that it
		// "remains in place".
		return "Session ended before depositing its handoff note.", domain.HandoffAbandonSessionEnded, true, false, false
	}
	if h.State == domain.HandoffStateNote && h.NoteDeposited {
		// Pre-compaction deposit queued for owner pace already has its note (#2412).
		return "", "", false, false, false
	}
	if h.DueAt != nil && !h.DueAt.After(now) {
		if h.State == domain.HandoffStateNote {
			// Any relay handoff (manual or auto) still waiting for its note on
			// an open session is rescued with a no-note emergency successor
			// instead of being abandoned; only hibernate or a refused rescue
			// falls through to abandonment.
			if handled, rescued := s.tryRescueExpiredHandoff(ctx, h, now); handled {
				return "", "", false, true, rescued
			}
			return "Handoff note deadline expired.", domain.HandoffAbandonNoteExpired, false, false, false
		}
		return "Successor session declaration deadline expired.", domain.HandoffAbandonSuccessorNotDeclared, false, false, false
	}
	if h.State == domain.HandoffStateLaunch && (h.ActionState == domain.ActionStateFailed || h.ActionState == domain.ActionStateRejected || h.ActionState == domain.ActionStateCancelled) {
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

// finishPendingHandoffEnd completes one pending gentle end unless the session
// is still working in its turn.
func (s *Service) finishPendingHandoffEnd(ctx context.Context, pe workerports.PendingHandoffEnd, now time.Time) (bool, domain.Action, error) {
	force := pe.ImmediateEnd || now.Sub(pe.WaitEndsAt) >= s.cfg.HandoffGentleEndMaxWait
	if !pe.SessionEnded && !force && s.ephemeral != nil {
		pres, err := s.ephemeral.GetPresence(ctx, pe.SessionID)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("handoff gentle end: presence read failed, skipping pass",
					slog.Int64("handoff_id", pe.ID),
					slog.Int64("session_id", pe.SessionID),
					slog.String("error", err.Error()),
				)
			}
			return false, domain.Action{}, nil
		}
		if pres != nil && pres.InTurn != nil && *pres.InTurn {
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
		line := domain.HandoffLineRelayed(successorLabel(pe))
		_, err = s.stores.ThreadOutputs.InsertBreadcrumb(txCtx, pe.AgentID, &pe.SessionID, nil, domain.BreadcrumbKindSignal, line, nil, now)
		return err
	})
	if err != nil {
		return false, domain.Action{}, err
	}
	return done, act, nil
}

func successorLabel(pe workerports.PendingHandoffEnd) string {
	if pe.SuccessorLabel != "" {
		return pe.SuccessorLabel
	}
	return "successor"
}

func (s *Service) launchPendingHandoffEnd(txCtx context.Context, pe workerports.PendingHandoffEnd, now time.Time, act *domain.Action, done *bool) error {
	var (
		parentActionID *int64
		spawnActPtr    *domain.Action
	)
	spawnAct, spawnErr := s.stores.Actions.FindSpawnActionForSession(txCtx, pe.SessionID, pe.MachineID, pe.SessionKey)
	if spawnErr != nil && !errors.Is(spawnErr, domain.ErrNotFound) {
		return spawnErr
	}
	if spawnErr == nil {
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
		Reason:     fmt.Sprintf("handed off to %s", successorLabel(pe)),
		EndReason:  apiv3.SessionEndHandoff,
		HandoffID:  pe.ID,
		SpawnAct:   spawnActPtr,
	})
	if pErr != nil {
		return pErr
	}
	var txErr error
	*act, txErr = s.stores.Actions.CreateWorkerAction(txCtx, domain.Action{
		Type:                 domain.ActionTypeSessionTerminate,
		TargetSessionID:      &pe.SessionID,
		TargetInstallationID: pe.InstallationID,
		RequesterKind:        domain.RequesterKind(pe.RequesterKind),
		RequesterAgentID:     pe.RequesterAgentID,
		RequesterSessionID:   pe.RequesterSessionID,
		RequesterHandle:      pe.RequesterHandle,
		OriginThreadID:       pe.OriginThreadID,
		ParentActionID:       parentActionID,
		Depth:                1,
		State:                domain.ActionStateRequested,
		Parameters:           params,
		RequestedAt:          now,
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
		for _, ch := range s.threadEventChannels(ctx, ev.ThreadID) {
			busEvent.Channel = ch
			_ = s.bus.Publish(ctx, ch, busEvent)
		}
	}
}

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
