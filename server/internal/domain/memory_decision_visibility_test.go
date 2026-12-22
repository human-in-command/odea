package domain

import (
	"testing"
	"time"
)

func TestMemoryDecisionVisible(t *testing.T) {
	card := MemoryDecisionFacts{Source: MemoryDecisionSourceCard, MessageID: 10, ThreadScope: ThreadScopePersonal, SameOwner: true, InCallerProject: true}
	line := card
	line.Source = MemoryDecisionSourceRegister
	unplaced := line
	unplaced.MessageID = 0
	team := card
	team.ThreadScope = ThreadScopeTeam
	foreign := card
	foreign.SameOwner = false
	elsewhere := card
	elsewhere.InCallerProject = false

	all := ThreadReadAccess{Level: ThreadReadParticipant}
	from := ThreadReadAccess{Level: ThreadReadParticipant, ReadsFrom: 11}
	free := ThreadReadAccess{Level: ThreadReadFree}

	cases := []struct {
		name   string
		access ThreadReadAccess
		facts  MemoryDecisionFacts
		want   bool
	}{
		{"participant sees a card", all, card, true},
		{"participant sees a line without message", all, unplaced, true},
		{"card before the read point", from, card, false},
		{"line before the read point", from, line, false},
		{"line without message and a read point", from, unplaced, false},
		{"card at the read point", ThreadReadAccess{Level: ThreadReadParticipant, ReadsFrom: 10}, card, true},
		{"open thread not joined, own project", free, card, true},
		{"open thread not joined, register line", free, line, false},
		{"team thread not joined", free, team, false},
		{"open thread of another owner", free, foreign, false},
		{"open thread of another project", free, elsewhere, false},
		{"invitation thread", NoThreadReadAccess(), card, false},
		{"unknown level", ThreadReadAccess{}, card, false},
	}
	for _, c := range cases {
		if got := MemoryDecisionVisible(c.access, c.facts); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMemoryProjectMatches(t *testing.T) {
	repo := ProjectIndexRepo{DisplayName: "Acme/Widget", CanonicalKey: "forge.test/acme/widget"}
	for filter, want := range map[string]bool{"": true, "acme/widget": true, "WIDGET": true, "acme": false, "gadget": false} {
		if got := MemoryProjectMatches(repo, filter); got != want {
			t.Errorf("filter %q: got %v, want %v", filter, got, want)
		}
	}
}

func TestMemoryDecisionBefore(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 6_000_000, time.UTC)
	d := MemoryDecision{ID: 5, At: at.Add(400 * time.Microsecond)}
	cases := []struct {
		name string
		c    MemoryCursor
		want bool
	}{
		{"older than the cursor", MemoryCursor{At: at.Add(time.Second), Kind: MemoryResultKindDecision, ID: 1}, true},
		{"newer than the cursor", MemoryCursor{At: at.Add(-time.Second), Kind: MemoryResultKindDecision, ID: 9}, false},
		{"same millisecond, lower id", MemoryCursor{At: at, Kind: MemoryResultKindDecision, ID: 6}, true},
		{"the cursor itself", MemoryCursor{At: at, Kind: MemoryResultKindDecision, ID: 5}, false},
		{"same millisecond, after a message", MemoryCursor{At: at, Kind: MemoryResultKindMessage, ID: 1}, true},
	}
	for _, c := range cases {
		if got := MemoryDecisionBefore(d, c.c); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
