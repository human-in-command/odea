package domain

import (
	"fmt"
	"strings"
	"time"
)

// Deterministic timing guards for the single handoff-note reminder (#858): no heuristic and no prompt text is involved.
// Every decision is a pure comparison of recorded timestamps and presence flags handed in by the caller.
const (
	// HandoffNoteReminderPostAckGuard keeps the post-ack path from firing on
	// the connector's alive_idle acknowledgement racing the start of the turn
	// that carries the signal (~300 ms after deposit, before the turn starts).
	HandoffNoteReminderPostAckGuard = 15 * time.Second
	// Safety net: a session still awaiting its note 90s after the signal acknowledgement is reminded
	// even when no busy observation was recorded.
	HandoffNoteReminderIdleFallback = 90 * time.Second
	HandoffNoteReminderGraceFloor   = 2 * time.Minute
)

const (
	HandoffNoteReminderTriggerTurnEnd   = "turn_end_after_ack"
	HandoffNoteReminderTriggerIdleSweep = "idle_fallback"
)

// The caller stamps Now; the domain never reads a clock.
type HandoffNoteReminderInput struct {
	State             string
	NoteSignalAckedAt *time.Time
	NoteRemindedAt    *time.Time
	LastBusyAt        *time.Time
	Ended             bool
	Held              bool
	CreditPaused      bool
	AccountSuspended  bool
	HasDeliverer      bool
	InTurn            bool
	ActivityState     string
	PulseState        string
	Now               time.Time
}

type HandoffNoteReminderDecision struct {
	Remind  bool
	Trigger string
}

type HandoffNoteReminderCandidate struct {
	HandoffID int64
	SessionID int64
}

func ShouldRemindHandoffNote(in HandoffNoteReminderInput) HandoffNoteReminderDecision {
	if in.State != HandoffStateNote || in.NoteRemindedAt != nil || in.NoteSignalAckedAt == nil {
		return HandoffNoteReminderDecision{}
	}
	if in.Ended || in.Held || in.CreditPaused || in.AccountSuspended || !in.HasDeliverer {
		return HandoffNoteReminderDecision{}
	}
	if in.InTurn || in.ActivityState == "working" || in.PulseState == "alive_busy" {
		return HandoffNoteReminderDecision{}
	}
	ackedAt := in.NoteSignalAckedAt
	if in.LastBusyAt != nil && !in.LastBusyAt.Before(*ackedAt) &&
		in.Now.Sub(*ackedAt) >= HandoffNoteReminderPostAckGuard {
		return HandoffNoteReminderDecision{Remind: true, Trigger: HandoffNoteReminderTriggerTurnEnd}
	}
	if in.Now.Sub(*ackedAt) >= HandoffNoteReminderIdleFallback {
		return HandoffNoteReminderDecision{Remind: true, Trigger: HandoffNoteReminderTriggerIdleSweep}
	}
	return HandoffNoteReminderDecision{}
}

func HandoffNoteReminderDueAt(_, now time.Time) time.Time {
	return now.Add(HandoffNoteReminderGraceFloor)
}

func BuildHandoffNoteReminderLine(sessionCode, sessionRole, triggerKind string, dueAt time.Time) string {
	var line string
	switch strings.TrimSpace(triggerKind) {
	case HandoffTriggerHibernate:
		line = sessionCode + " (" + sessionRole + "): handoff note requested, you write it. Warm hibernation reminder: your turn ended without depositing your handoff note. " +
			"Deposit your handoff note now (odea help handoff-note; then odea handoff-note)"
	case HandoffTriggerAuto:
		line = sessionCode + " (" + sessionRole + "): handoff note requested, you write it. Auto handoff reminder: your turn ended without depositing your handoff note. " +
			"Deposit your handoff note now (odea help handoff-note; then odea handoff-note)"
	default:
		line = sessionCode + " (" + sessionRole + "): handoff note requested, you write it. Handoff reminder: your turn ended without depositing the requested handoff note. " +
			"Deposit your handoff note now (odea help handoff-note; then odea handoff-note)"
	}
	if !dueAt.IsZero() {
		line += fmt.Sprintf(" before %s UTC.", dueAt.UTC().Format("2006-01-02 15:04"))
	} else {
		line += "."
	}
	return TruncateBreadcrumbLine(line)
}
