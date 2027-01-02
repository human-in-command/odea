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

func TestAReplacedThreadKeepsItsWakeupsPausedPG(t *testing.T) {
	plan := presentPlan(ownerThere, deskThere)
	for _, text := range []string{"By the desk", "By the owner", "Running"} {
		plan.Threads[0].Wakeups = append(plan.Threads[0].Wakeups, domain.PlanWakeup{Every: domain.PlanDuration(2 * time.Hour), Seats: []domain.SeatKey{"desk"}, Text: text})
	}
	ctx, links := newLinkBenchOn(t, plan)
	msgs, former := links.messages(), links.daily(links.crew)
	pausedAt := links.now.Add(time.Minute)
	before, err := msgs.ListWakeups(ctx, former, false)
	if err != nil || len(before) != 3 {
		t.Fatalf("wake-ups of the former thread = %+v, %v, want 3", before, err)
	}
	for _, wakeup := range before {
		if wakeup.Body == "Running" {
			continue
		}
		var bySeat domain.SeatKey
		if wakeup.Body == "By the desk" {
			bySeat = "desk"
		}
		if _, err := msgs.PauseWakeup(ctx, former, wakeup.Number, bySeat, pausedAt); err != nil {
			t.Fatalf("pause %q: %v", wakeup.Body, err)
		}
	}
	links.link()

	after, err := msgs.ListWakeups(ctx, links.thread, false)
	if err != nil || len(after) != 3 {
		t.Fatalf("wake-ups of the linked thread = %+v, %v, want 3", after, err)
	}
	var running int64
	for _, wakeup := range after {
		switch wakeup.Body {
		case "Running":
			running = wakeup.ID
			if wakeup.IsPaused() {
				t.Errorf("the running wake-up came back paused: %+v", wakeup)
			}
		case "By the desk", "By the owner":
			wantSeat := map[string]domain.SeatKey{"By the desk": "desk"}[wakeup.Body]
			if !wakeup.IsPaused() || !wakeup.PausedAt.Equal(pausedAt) || wakeup.PausedBySeat != wantSeat {
				t.Errorf("%q: paused at %v by %q, want %v by %q", wakeup.Body, wakeup.PausedAt, wakeup.PausedBySeat, pausedAt, wantSeat)
			}
		default:
			t.Errorf("unexpected wake-up %+v", wakeup)
		}
	}
	worker := postgres.NewWorkerRepo(links.pool).WithContentEncryption(domain.ContentEncryptionOn, links.ring)
	claimed, err := worker.ClaimDueWakeups(ctx, time.Now().Add(3*time.Hour), 10)
	if err != nil || len(claimed) != 1 || claimed[0].ID != running {
		t.Errorf("due after the link = %+v, %v, want only wake-up %d", claimed, err, running)
	}
}
