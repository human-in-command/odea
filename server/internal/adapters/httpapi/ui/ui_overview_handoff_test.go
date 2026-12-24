package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestOverviewSessionEntryCarriesHandoffState(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	var listening, busy, silent int
	b := &overviewSessionBuild{now: now, listening: &listening, busy: &busy, silent: &silent}

	awaited := b.buildOverviewSessionEntry(overviewSessRow{id: 1, code: "h1", lastSeenAt: now, handoffState: string(domain.HandoffStateNote)})
	if awaited.Handoff == nil || awaited.Handoff.State != domain.HandoffStateNote {
		t.Fatalf("awaited note: handoff = %+v, want state %q", awaited.Handoff, domain.HandoffStateNote)
	}
	raw, err := json.Marshal(awaited)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"handoff":{"state":"handoff_note"}`) {
		t.Fatalf("awaited note: wire form lacks handoff: %s", raw)
	}

	none := b.buildOverviewSessionEntry(overviewSessRow{id: 2, code: "h2", lastSeenAt: now})
	if none.Handoff != nil {
		t.Fatalf("no open handoff: handoff = %+v, want nil", none.Handoff)
	}
	raw, err = json.Marshal(none)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"handoff":`) {
		t.Fatalf("no open handoff: key present in %s", raw)
	}
}
