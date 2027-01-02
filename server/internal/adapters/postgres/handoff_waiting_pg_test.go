package postgres_test

import (
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestAKeptNoteStaysWithItsHandoffOncePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk := bench.declare("aaaaa")
	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	created, err := handoffs.CreateHandoff(ctx, domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	})
	if err != nil {
		t.Fatalf("create the handoff: %v", err)
	}
	kept, err := handoffs.KeepHandoffNote(ctx, created.ID, "the note", bench.now)
	if err != nil || kept.State != domain.HandoffStateNote || kept.HandoffNote != "the note" || kept.DepositedAt == nil || kept.ActionID != nil {
		t.Fatalf("kept %+v, %v", kept, err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "another", bench.now); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a second note: %v, want a conflict", err)
	}
}

func TestALaunchRepeatedFindsTheCrewHoldingItsPlacePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk := bench.declare("aaaaa")
	crew := bench.team()
	launch, err := postgres.NewOrchestrationRepo(bench.pool).CreateAction(ctx, domain.Action{
		Type: domain.ActionTypeSessionSpawn, TargetSessionID: &desk, RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea", RequestedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create the launch: %v", err)
	}
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, action_id, started_at) VALUES ($1, 'desk', $2, $3)`, crew, launch.ID, bench.now)
	for actionID, want := range map[int64]int64{launch.ID: crew, launch.ID + 1: 0} {
		asked := bench.ask(domain.StructureGestureLaunchSession, 0, desk)
		asked.Repeats = actionID
		around, err := bench.repo.ReadGestureSurroundings(ctx, asked)
		if err != nil || around.Reserved != want {
			t.Errorf("launch %d: reserved %d, %v, want %d", actionID, around.Reserved, err, want)
		}
	}
}

func TestAWaitingHandoffCancelledByAClosingSaysSoPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	thread := bench.thread("work", desk, desk, peer)
	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	waiting := domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	}
	created, err := handoffs.CreateHandoff(ctx, waiting)
	if err != nil {
		t.Fatalf("create the handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "the note", bench.now); err != nil {
		t.Fatalf("keep the note: %v", err)
	}
	waiting.TriggerKind = domain.HandoffTriggerHibernate
	if _, err := handoffs.CreateHandoff(ctx, waiting); err == nil {
		t.Error("a hibernation was accepted over a waiting handoff")
	}
	if _, err := handoffs.SilentlyCancelPendingHandoffNotes(ctx, desk, domain.HandoffAbandonSessionEnded, "closed", bench.now); err != nil {
		t.Fatalf("close: %v", err)
	}
	cancelled, err := handoffs.GetHandoffByID(ctx, created.ID)
	if err != nil || cancelled.State != domain.HandoffStateAbandoned || cancelled.HandoffNote != "the note" {
		t.Errorf("cancelled %+v, %v", cancelled, err)
	}
	var lines int
	if err := bench.pool.QueryRow(ctx, `SELECT COUNT(*) FROM messages WHERE thread_id = $1 AND event_data->'handoff'->>'stage' = $2`,
		thread, domain.HandoffLineStageSuccessorCancelled).Scan(&lines); err != nil || lines != 1 {
		t.Errorf("%d cancelled lines, %v", lines, err)
	}
}

func TestAWaitingHandoffOfASessionThatClosesSaysSoPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	desk, peer := bench.declare("aaaaa"), bench.declare("bbbbb")
	thread := bench.thread("work", desk, desk, peer)
	handoffs := postgres.NewOrchestrationRepo(bench.pool)
	due := bench.now.Add(time.Hour)
	waiting := domain.Handoff{
		SessionID: desk, AgentID: bench.claude, State: domain.HandoffStateNote, RequesterKind: domain.RequesterKindHuman,
		RequesterHandle: "owner", OwnerUserID: &bench.user, RequestedAt: bench.now, DueAt: &due, TriggerKind: domain.HandoffTriggerManual,
	}
	created, err := handoffs.CreateHandoff(ctx, waiting)
	if err != nil {
		t.Fatalf("create the handoff: %v", err)
	}
	if _, err := handoffs.KeepHandoffNote(ctx, created.ID, "the note", bench.now); err != nil {
		t.Fatalf("keep the note: %v", err)
	}
	if _, err := postgres.NewSessionRepo(bench.pool).CloseSession(ctx, desk, apiv3.SessionEndStopRequested, bench.now); err != nil {
		t.Fatalf("close: %v", err)
	}
	cancelled, err := handoffs.GetHandoffByID(ctx, created.ID)
	if err != nil || cancelled.State != domain.HandoffStateAbandoned || cancelled.HandoffNote != "the note" {
		t.Errorf("cancelled %+v, %v", cancelled, err)
	}
	var lines int
	if err := bench.pool.QueryRow(ctx, `SELECT COUNT(*) FROM messages WHERE thread_id = $1 AND event_data->'handoff'->>'stage' = $2`,
		thread, domain.HandoffLineStageSuccessorCancelled).Scan(&lines); err != nil || lines != 1 {
		t.Errorf("%d cancelled lines, %v", lines, err)
	}
}
