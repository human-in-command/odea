package postgres_test

import (
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func TestCrewPauseFollowsWakeupTargetsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crewID := bench.install(ledPlan(true), nil)
	lead, dev := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crewID, "lead", lead)
	bench.hold(crewID, "desk", dev)
	pgExec(t, ctx, bench.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, crewID, string(domain.CrewBlocks))
	otherCrew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: bench.create(ledPlan(true), nil), Version: 1, Name: "Annex", Mode: domain.CrewBlocks, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create other crew: %v", err)
	}
	devLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, dev)

	sharedThread, ownThread := bench.personal(), bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $3, $4, 'member', $6), ($1, $3, $5, 'member', $6), ($2, $3, $5, 'member', $6)`,
		sharedThread, ownThread, bench.claude, lead, dev, bench.now)

	msgs := bench.messages()
	due := bench.now.Add(10 * time.Minute)
	create := func(label string, wakeup domain.Wakeup) domain.Wakeup {
		t.Helper()
		wakeup.Body, wakeup.FirstFireAt, wakeup.EndsAt, wakeup.NextFireAt = label, due, &due, &due
		wakeup.SetByAgent, wakeup.SetBySession, wakeup.SetAt = bench.claude, &dev, bench.now
		created, err := msgs.CreateWakeup(ctx, wakeup)
		if err != nil {
			t.Fatalf("create %s: %v", label, err)
		}
		return created
	}
	selfInShared := create("self among others", domain.Wakeup{ThreadID: sharedThread, TargetLineageID: &devLineage})
	seatInShared := create("seat among others", domain.Wakeup{ThreadID: sharedThread, TargetCrewID: &crewID, TargetSeats: []domain.SeatKey{"desk"}})
	seatAlone := create("seat alone in its thread", domain.Wakeup{ThreadID: ownThread, TargetCrewID: &crewID, TargetSeats: []domain.SeatKey{"desk"}})
	otherSeat := create("seat of a running crew", domain.Wakeup{ThreadID: sharedThread, TargetCrewID: &otherCrew, TargetSeats: []domain.SeatKey{"desk"}})

	for _, want := range []struct {
		number int
		seats  []domain.SeatKey
	}{{selfInShared.Number, []domain.SeatKey{"desk"}}, {seatInShared.Number, []domain.SeatKey{"desk"}}} {
		read, err := msgs.ReadWakeupPauseContext(ctx, sharedThread, want.number, bench.user, &lead)
		if err != nil || read.ThreadCrewID != crewID || !slices.Equal(read.TargetSeats, want.seats) {
			t.Errorf("pause context of wake-up %d = %+v, %v, want seats %v of crew %d", want.number, read, err, want.seats, crewID)
		}
	}

	pauseAt := bench.now.Add(time.Minute)
	if err := bench.crews.SetCrewManualPause(ctx, crewID, &pauseAt, "lead"); err != nil {
		t.Fatalf("pause crew: %v", err)
	}
	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	claimed, err := worker.ClaimDueWakeups(ctx, due.Add(time.Minute), 10)
	if err != nil {
		t.Fatalf("claim while paused: %v", err)
	}
	var got []int64
	for _, row := range claimed {
		got = append(got, row.ID)
	}
	if want := []int64{selfInShared.ID, otherSeat.ID}; !slices.Equal(got, want) {
		t.Errorf("claimed while the crew is paused = %v, want %v (blocked: %d, %d)", got, want, seatInShared.ID, seatAlone.ID)
	}
}

func TestWakeupReachesASeatWaitingForItsSuccessorPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crewID := bench.install(ledPlan(true), nil)
	dev := bench.declare("aaaaa")
	bench.hold(crewID, "desk", dev)
	lineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, dev)
	thread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		thread, bench.claude, dev, bench.now)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, dev, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, requested_at, deposited_at, due_at)
		VALUES ($1, $2, 'handoff_note', 'human', 'alice', $3, 'note', $4, $4, $5)`, dev, bench.claude, bench.user, bench.now, bench.now.Add(time.Hour))

	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	want := []workerports.WakeupRecipientTarget{{SessionID: dev, LineageID: lineage}}
	for label, row := range map[string]workerports.WakeupRow{
		"whole thread":  {ThreadID: thread},
		"self":          {ThreadID: thread, TargetLineageID: &lineage},
		"seat":          {ThreadID: thread, TargetCrewID: &crewID, TargetSeats: []domain.SeatKey{"desk"}},
		"standing crew": {ThreadID: bench.standing(crewID)},
	} {
		if got, err := worker.ResolveWakeupRecipients(ctx, row); err != nil || !slices.Equal(got.Targets, want) {
			t.Errorf("%s: recipients = %+v, %v, want %+v", label, got, err, want)
		}
	}
}
