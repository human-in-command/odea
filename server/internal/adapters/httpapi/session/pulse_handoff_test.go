package session

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

func TestPulseAwaitedNoteIsHandoffWithoutHibernation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	sctx := pulseSessionContext{now: now, isOwned: true}
	row := sessionports.PulseOpenSessionRow{
		SessionID:    40,
		Code:         "s40",
		HandoffState: string(domain.HandoffStateNote),
		WakeMode:     domain.WakeModePush,
		StartedAt:    now,
		LastSeenAt:   now,
	}
	got, _ := buildPulseSessionJSON(row, sctx)
	if got.Handoff == nil || got.Handoff.State != domain.HandoffStateNote {
		t.Fatalf("handoff = %+v, want state %q", got.Handoff, domain.HandoffStateNote)
	}
	if got.Hibernated != nil {
		t.Fatalf("hibernated = %v, want absent for an awaited note", *got.Hibernated)
	}
}
