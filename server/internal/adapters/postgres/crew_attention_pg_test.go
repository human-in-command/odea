package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestWhatNeedsAttentionIsReadFromTheCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, session := bench.crew("Shop"), bench.declare("aaaaa")
	bench.hold(crew, "desk", session)

	facts, err := bench.crews.ReadAttentionFacts(ctx, bench.user, crew, bench.now.Add(-7*24*time.Hour))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(facts.Holds) != 1 || facts.Holds[0].Seat != domain.SeatKey("desk") || facts.Holds[0].EndedAt != nil ||
		len(facts.Requests) != 0 || len(facts.Observations) != 0 || len(facts.Threads) != 0 {
		t.Errorf("facts = %+v", facts)
	}
}
