package handoff

// Handoff-note reminder (#858): exactly one, claimed atomically in PostgreSQL with its breadcrumb;
// the machine's delivery channel is woken only after the commit.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
)

// The sweeper calls it on every tick, before overdue handoffs are abandoned.
type HandoffNoteReminderSweeper interface {
	SweepHandoffNoteReminders(ctx context.Context) (int, error)
}

// Concurrent callers (metrics, activity, connector wait, sweeper) produce one reminder: the
// losers see the claim stamp and stay silent.
func (s *Service) MaybeSendHandoffNoteReminder(ctx context.Context, sessionID int64) (bool, error) {
	if s == nil || s.stores.HandoffReminders == nil || sessionID <= 0 {
		return false, nil
	}
	h, err := s.stores.HandoffCore.GetActiveHandoffBySession(ctx, sessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return s.maybeSendHandoffNoteReminderFor(ctx, h, s.nowUTC())
}

func (s *Service) MaybeSendHandoffNoteReminders(ctx context.Context, sessionIDs []int64) (int, error) {
	if s == nil || s.stores.HandoffReminders == nil || len(sessionIDs) == 0 {
		return 0, nil
	}
	activeBySession, err := s.stores.HandoffReminders.GetActiveHandoffsBySessions(ctx, sessionIDs)
	if err != nil {
		return 0, err
	}
	if len(activeBySession) == 0 {
		return 0, nil
	}
	matchedIDs := make([]int64, 0, len(activeBySession))
	for sid := range activeBySession {
		matchedIDs = append(matchedIDs, sid)
	}
	slices.Sort(matchedIDs)
	now := s.nowUTC()
	sent := 0
	var errs []error
	for _, sid := range matchedIDs {
		one, rErr := s.maybeSendHandoffNoteReminderFor(ctx, activeBySession[sid], now)
		if rErr != nil {
			errs = append(errs, rErr)
			continue
		}
		if one {
			sent++
		}
	}
	return sent, errors.Join(errs...)
}

func (s *Service) nowUTC() time.Time {
	if s.clock != nil {
		return s.clock.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) maybeSendHandoffNoteReminderFor(ctx context.Context, h domain.Handoff, now time.Time) (bool, error) {
	input, st, err := s.handoffNoteReminderInput(ctx, h, now)
	if err != nil {
		return false, err
	}
	if !domain.ShouldRemindHandoffNote(input).Remind {
		return false, nil
	}
	return s.claimAndSendHandoffNoteReminder(ctx, s.stores.HandoffReminders, h, st.MachineID, now)
}

// The worker sweeper's safety net for sessions whose turn end was never observed.
func (s *Service) SweepHandoffNoteReminders(ctx context.Context) (int, error) {
	if s == nil || s.stores.HandoffReminders == nil {
		return 0, nil
	}
	candidates, err := s.stores.HandoffReminders.ListHandoffNoteReminderCandidates(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, c := range candidates {
		one, err := s.MaybeSendHandoffNoteReminder(ctx, c.SessionID)
		if err != nil {
			return sent, err
		}
		if one {
			sent++
		}
	}
	return sent, nil
}

func (s *Service) handoffNoteReminderInput(ctx context.Context, h domain.Handoff, now time.Time) (domain.HandoffNoteReminderInput, domain.DeliverySessionState, error) {
	st, err := s.stores.Delivery.GetDeliverySessionState(ctx, h.SessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.HandoffNoteReminderInput{}, st, nil
	}
	if err != nil {
		return domain.HandoffNoteReminderInput{}, st, err
	}
	if st.SessionID == 0 {
		// Unknown session: the rule must not fire on partial facts. The
		// zero input carries no acknowledgement, so it never reminds.
		return domain.HandoffNoteReminderInput{Now: now}, st, nil
	}
	var presence ports.SessionPresence
	if s.ephemeral != nil {
		p, err := s.ephemeral.GetPresence(ctx, h.SessionID)
		if err != nil {
			return domain.HandoffNoteReminderInput{}, st, err
		}
		if p != nil {
			presence = *p
		}
	}
	inTurn := presence.InTurn != nil && *presence.InTurn
	return domain.HandoffNoteReminderInput{
		State:             h.State,
		NoteSignalAckedAt: h.NoteSignalAckedAt,
		NoteRemindedAt:    h.NoteRemindedAt,
		LastBusyAt:        presence.LastBusyAt,
		Ended:             st.EndedAt != nil,
		Held:              st.HeldAt != nil,
		CreditPaused:      st.CreditPaused,
		AccountSuspended:  st.Suspended,
		HasDeliverer:      st.Deliverer == "connector",
		InTurn:            inTurn,
		ActivityState:     presence.ActivityState,
		PulseState:        presence.PulseState,
		Now:               now,
	}, st, nil
}

func (s *Service) claimAndSendHandoffNoteReminder(ctx context.Context, reminderRepo handoffports.HandoffReminderRepository, h domain.Handoff, machineID int64, now time.Time) (bool, error) {
	if h.DueAt == nil || s.tx == nil {
		return false, nil
	}
	graceDueAt := domain.HandoffNoteReminderDueAt(*h.DueAt, now)
	var code, role string
	if s.sessions != nil {
		sess, err := s.sessions.GetSessionByID(ctx, h.SessionID)
		if err != nil {
			s.deferredLogger().WarnContext(ctx, "read session for handoff note reminder failed",
				slog.Int64("handoff_id", h.ID),
				slog.Int64("session_id", h.SessionID),
				slog.String("error", err.Error()),
			)
		} else {
			code = sess.Code
			role = sess.Role
		}
	}
	line := domain.BuildHandoffNoteReminderLine(code, role, h.TriggerKind, graceDueAt)
	claimed := false
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		var one domain.Handoff
		one, claimed, err = reminderRepo.ClaimHandoffNoteReminder(txCtx, h.ID, now, graceDueAt)
		if err != nil || !claimed {
			return err
		}
		sid := one.SessionID
		_, err = s.stores.HandoffRelay.InsertSessionBreadcrumb(txCtx, one.AgentID, &sid, domain.BreadcrumbKindSignal, line, now)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("send handoff note reminder for handoff %d: %w", h.ID, err)
	}
	if !claimed {
		return false, nil
	}
	s.publishHandoffNoteReminder(ctx, machineID, h.ID, h.SessionID, now)
	return true, nil
}

func (s *Service) publishHandoffNoteReminder(ctx context.Context, machineID, handoffID, sessionID int64, now time.Time) {
	if s.bus == nil || machineID <= 0 {
		return
	}
	// The payload holds integers only: it cannot fail to encode.
	ev, _ := ports.NewEvent(domain.LiveHandoffNoteReminder{HandoffID: handoffID, SessionID: sessionID}, "", now)
	_ = s.bus.Publish(ctx, shared.MachineDeliveryChannel(machineID), ev)
}
