package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestAttentionWaitingHandoffReadFromPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, desk, bench.now)
	thread := bench.thread("work", desk, desk, peer)

	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	since := bench.now.Add(-2 * time.Hour)
	due := bench.now.Add(time.Hour)
	created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: since, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	})
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "waiting note", since); err != nil {
		t.Fatalf("keep note: %v", err)
	}
	if err := handoffs.RecordHandoffWaitCause(ctx, created.ID, domain.HandoffWaitLevelsUnread, since); err != nil {
		t.Fatalf("record wait cause: %v", err)
	}

	facts, err := postgres.NewCrewRepo(bench.pool).ReadAttentionFacts(ctx, bench.user, crew, bench.now)
	if err != nil {
		t.Fatalf("ReadAttentionFacts: %v", err)
	}
	if len(facts.Handoffs) != 1 {
		t.Fatalf("facts.Handoffs = %+v, want 1", facts.Handoffs)
	}
	got := facts.Handoffs[0]
	if got.HandoffID != created.ID || got.Seat != "desk" || got.Cause != domain.HandoffWaitLevelsUnread || got.ThreadID != thread {
		t.Fatalf("got waiting handoff = %+v, want id=%d seat=desk cause=levels_unread thread=%d", got, created.ID, thread)
	}
}
