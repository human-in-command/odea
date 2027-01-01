package domain

import (
	"strings"
	"testing"
)

func TestAPlacedSessionReadsWhereItsBriefRanks(t *testing.T) {
	name := "Alice"
	for brief, first := range map[string]string{
		"Greet.": "Alice placed you in a seat. The brief of your seat, below, comes after what Alice tells you and before the brief you were launched with.",
		"  ":     "Alice placed you in a seat. Its limits are below.",
	} {
		held := &WelcomeSeat{Crew: "Shop", Seat: "desk", Plan: StructurePlan{Seats: []Seat{{Key: "desk", Name: "Front desk", Brief: brief}}}}
		lines := strings.Split(LineToPlacedSession(held, WelcomeAskHuman{Name: &name}), "\n")
		if lines[0] != first {
			t.Errorf("brief %q: first line %q, want %q", brief, lines[0], first)
		}
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, "Above you: Alice") {
			t.Errorf("brief %q: last line %q", brief, last)
		}
	}
}
