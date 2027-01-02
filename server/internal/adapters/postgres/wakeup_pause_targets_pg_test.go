package postgres_test

import (
	"errors"
	"net/http"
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

func TestWakeupPauseTargetsNeverFallBackToAnotherCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crewA := bench.install(ledPlan(true), nil)
	leadA, devA, unseatedA := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crewA, "lead", leadA)
	bench.hold(crewA, "desk", devA)
	unseatedALineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, unseatedA)

	box := bench.strangerBox()
	unseatedB := bench.declareOn(box, "ddddd")
	unseatedBLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, unseatedB)
	bobStruct, err := bench.structures.CreateStructure(ctx, domain.StructureRecord{
		OwnerUserID: box.user, CreatedAt: bench.now,
	}, domain.StructureVersion{
		Name: "Peer", Purpose: "Peer work", Plan: ledPlan(true), Reason: "Draft", CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create peer structure: %v", err)
	}
	crewB, err := bench.crews.CreateCrew(ctx, box.user, domain.Crew{
		StructureID: bobStruct, Version: 1, Name: "Peer crew", Mode: domain.CrewBlocks, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create peer crew: %v", err)
	}
	leadB, devB := bench.declareOn(box, "eeeee"), bench.declareOn(box, "fffff")
	for _, placement := range []struct {
		seat    domain.SeatKey
		session int64
	}{{"lead", leadB}, {"desk", devB}} {
		if _, err := bench.crews.HoldSeat(ctx, box.user, crewB, placement.seat, placement.session, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
			t.Fatalf("seat %s in peer crew: %v", placement.seat, err)
		}
	}
	devBLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, devB)

	removedCrew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: bench.create(ledPlan(true), nil), Version: 1, Name: "Retired", Mode: domain.CrewBlocks, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create retired crew: %v", err)
	}

	orgID := bench.id(`INSERT INTO organizations (name) VALUES ('Pause Scope Org') RETURNING id`)
	teamID := bench.id(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Ops') RETURNING id`, orgID)
	pgExec(t, ctx, bench.pool, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, teamID, bench.user, box.user)
	teamThread := bench.id(`INSERT INTO threads (subject, created_by, created_at, last_activity_at, scope, team_id)
		VALUES ('Shared ops', $1, $2, $2, 'team', $3) RETURNING id`, bench.claude, bench.now, teamID)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $7), ($1, $2, $4, 'member', $7), ($1, $5, $6, 'member', $7), ($1, $5, $8, 'member', $7)`,
		teamThread, bench.claude, leadA, devA, box.agent, unseatedB, bench.now, devB)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_agent_grants (thread_id, agent_id, granted_by, granted_at)
		VALUES ($1, $2, $3, $6), ($1, $4, $5, $6)`,
		teamThread, bench.claude, bench.user, box.agent, box.user, bench.now)

	personalShared := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $6), ($1, $2, $4, 'member', $6), ($1, $2, $5, 'member', $6)`,
		personalShared, bench.claude, leadA, devA, unseatedA, bench.now)

	standingA := bench.standing(crewA)
	msgs := bench.messages()
	svc := bench.messaging()
	svc.SetWakeupPauses(msgs)
	due := time.Now().UTC().Add(2 * time.Hour)

	create := func(label string, wakeup domain.Wakeup) domain.Wakeup {
		t.Helper()
		wakeup.Body, wakeup.FirstFireAt, wakeup.EndsAt, wakeup.NextFireAt, wakeup.SetAt = label, due, &due, &due, bench.now
		created, err := msgs.CreateWakeup(ctx, wakeup)
		if err != nil {
			t.Fatalf("create %s: %v", label, err)
		}
		return created
	}

	unseatedBSelf := create("peer unseated self", domain.Wakeup{
		ThreadID: teamThread, TargetLineageID: &unseatedBLineage, SetByAgent: box.agent, SetBySession: &unseatedB,
	})
	crewBSelf := create("peer crew self", domain.Wakeup{
		ThreadID: teamThread, TargetLineageID: &devBLineage, SetByAgent: box.agent, SetBySession: &devB,
	})
	unseatedASelf := create("own unseated self", domain.Wakeup{
		ThreadID: personalShared, TargetLineageID: &unseatedALineage, SetByAgent: bench.claude, SetBySession: &unseatedA,
	})
	removedCrewWk := create("retired crew target", domain.Wakeup{
		ThreadID: standingA, TargetCrewID: &removedCrew, TargetSeats: []domain.SeatKey{"desk"}, SetByAgent: bench.claude, SetBySession: &devA,
	})
	pgExec(t, ctx, bench.pool, `UPDATE crews SET removed_at = $2 WHERE id = $1`, removedCrew, bench.now)

	for _, check := range []struct {
		label      string
		threadID   int64
		wakeupNum  int
		wantHas    bool
		wantCrewID int64
		wantSeats  []domain.SeatKey
	}{
		{"unseated peer --self on team thread", teamThread, unseatedBSelf.Number, false, 0, nil},
		{"other crew --self on team thread", teamThread, crewBSelf.Number, true, crewB, []domain.SeatKey{"desk"}},
		{"unseated own --self on personal thread", personalShared, unseatedASelf.Number, false, 0, nil},
		{"removed target_crew_id on standing thread", standingA, removedCrewWk.Number, false, 0, nil},
	} {
		got, err := msgs.ReadWakeupPauseContext(ctx, check.threadID, check.wakeupNum, bench.user, &leadA)
		if err != nil || got.ThreadHasCrew != check.wantHas || got.ThreadCrewID != check.wantCrewID || !slices.Equal(got.TargetSeats, check.wantSeats) {
			t.Errorf("%s: pause context = %+v, %v, want hasCrew=%t crew=%d seats=%v",
				check.label, got, err, check.wantHas, check.wantCrewID, check.wantSeats)
		}
	}

	leadAActor := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, AgentID: bench.claude, SessionID: leadA}
	leadBActor := domain.Actor{Kind: domain.ActorSession, UserID: box.user, AgentID: box.agent, SessionID: leadB}
	aliceOp := domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	bobOp := domain.Actor{Kind: domain.ActorOperator, UserID: box.user}

	assertForbidden := func(label string, actor domain.Actor, threadID int64, number int) {
		t.Helper()
		_, err := svc.PauseWakeup(ctx, actor, threadID, number)
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Status != http.StatusForbidden {
			t.Errorf("%s: PauseWakeup err = %v, want 403", label, err)
		}
	}
	assertCanPauseResume := func(label string, actor domain.Actor, threadID int64, number int) {
		t.Helper()
		paused, err := svc.PauseWakeup(ctx, actor, threadID, number)
		if err != nil || !paused.IsPaused() {
			t.Fatalf("%s: PauseWakeup = (%+v, %v)", label, paused, err)
		}
		resumed, err := svc.ResumeWakeup(ctx, actor, threadID, number)
		if err != nil || resumed.Wakeup.IsPaused() {
			t.Fatalf("%s: ResumeWakeup = (%+v, %v)", label, resumed, err)
		}
	}

	assertForbidden("other crew top seat on unseated peer --self", leadAActor, teamThread, unseatedBSelf.Number)
	assertCanPauseResume("owner operator on unseated peer --self", bobOp, teamThread, unseatedBSelf.Number)

	assertForbidden("other crew top seat on peer crew --self", leadAActor, teamThread, crewBSelf.Number)
	assertForbidden("other member operator on peer crew --self", aliceOp, teamThread, crewBSelf.Number)
	assertCanPauseResume("peer crew superior on peer crew --self", leadBActor, teamThread, crewBSelf.Number)
	assertCanPauseResume("peer crew owner on peer crew --self", bobOp, teamThread, crewBSelf.Number)

	assertForbidden("crew top seat on unseated --self in personal thread", leadAActor, personalShared, unseatedASelf.Number)
	assertCanPauseResume("owner operator on unseated --self in personal thread", aliceOp, personalShared, unseatedASelf.Number)

	assertForbidden("thread crew top seat on removed target_crew_id", leadAActor, standingA, removedCrewWk.Number)
	assertCanPauseResume("owner operator on removed target_crew_id", aliceOp, standingA, removedCrewWk.Number)
}
