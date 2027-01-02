package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestCrewAutoPauseLiftAndManualPausePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan := ledPlan(true)
	plan.Seats[0].Levels = domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelExpert}
	plan.Seats[1].Levels = domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}
	crewID := bench.install(plan, nil)
	lead := bench.declare("aaaaa")
	bench.hold(crewID, "lead", lead)

	obs := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	work, ok, err := obs.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil || !ok {
		t.Fatalf("ReadCrewWork = (%v, %v)", ok, err)
	}

	onlyStandard := map[domain.CognitiveLevel]bool{domain.CognitiveLevelStandard: true}
	diff := domain.EvaluateCrewLevelAbsences(work.Situation.Plan, work.Situation.Sessions, onlyStandard, work.Situation.Absences, bench.now)
	if len(diff.Upsert) != 1 || diff.Upsert[0].Seat != "desk" {
		t.Fatalf("diff = %+v, want desk absence", diff)
	}
	needAlert, resumed, err := bench.crews.ApplyCrewAbsenceDiff(ctx, crewID, diff)
	if err != nil || resumed || len(needAlert) != 1 || needAlert[0] != "desk" {
		t.Fatalf("ApplyCrewAbsenceDiff = (%v, %v, %v)", needAlert, resumed, err)
	}

	// Without an open standing thread with the owner, alerted_at stays NULL.
	if alertTID, err := bench.crews.PostCrewPauseAlert(ctx, bench.user, crewID, needAlert, bench.now); err != nil || alertTID != 0 {
		t.Fatalf("PostCrewPauseAlert without standing thread = (%d, %v), want 0", alertTID, err)
	}
	if alertedCount := bench.id(`SELECT count(*) FROM crew_seat_absences WHERE crew_id = $1 AND alerted_at IS NOT NULL`, crewID); alertedCount != 0 {
		t.Fatalf("alerted_at stamped without writing a message: %d", alertedCount)
	}

	// With an open standing thread with the owner, alert writes a typed crew_paused event with the seat display name and stamps alerted_at.
	standing := bench.personal()
	humanAgent := bench.id(`INSERT INTO agents (user_id, name, agent_type) VALUES ($1, 'alice', 'human') RETURNING id`, bench.user)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, role, joined_at) VALUES ($1, $2, 'creator', $3)`, standing, humanAgent, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key)
		SELECT $1, id, structure_id, version_number, 'thread', 'daily' FROM crews WHERE id = $2`, standing, crewID)
	alertTID, err := bench.crews.PostCrewPauseAlert(ctx, bench.user, crewID, needAlert, bench.now)
	if err != nil || alertTID != standing {
		t.Fatalf("PostCrewPauseAlert with standing thread = (%d, %v), want %d", alertTID, err, standing)
	}
	if typedCount := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'crew_paused'`, standing); typedCount != 1 {
		t.Fatalf("crew_paused typed messages = %d, want 1", typedCount)
	}
	needAlertAgain, _, err := bench.crews.ApplyCrewAbsenceDiff(ctx, crewID, diff)
	if err != nil || len(needAlertAgain) != 0 {
		t.Fatalf("second ApplyCrewAbsenceDiff needAlert = %v, want empty", needAlertAgain)
	}

	atWork, err := bench.crews.GetCrewAtWork(ctx, bench.user, crewID)
	if err != nil || !atWork.IsPaused() || len(atWork.PausingSeats()) != 1 || atWork.PausingSeats()[0] != "desk" {
		t.Fatalf("GetCrewAtWork = %+v, %v", atWork, err)
	}

	work, ok, err = obs.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil || !ok || len(work.Situation.Absences) != 1 || work.Situation.Absences[0].PauseLifted {
		t.Fatalf("ReadCrewWork absences = %+v, %v", work.Situation.Absences, err)
	}

	facts, err := bench.crews.ReadAttentionFacts(ctx, bench.user, crewID, bench.now)
	if err != nil {
		t.Fatalf("ReadAttentionFacts: %v", err)
	}
	facts.Crew, facts.Plan, facts.Work = atWork.Crew, plan, work
	att := facts.Attention(bench.now)
	foundPaused := false
	for _, item := range att {
		if item.Kind == domain.AttentionCrewPaused && item.NextStep == domain.AttentionLiftPause && item.Seat == "desk" {
			foundPaused = true
		}
	}
	if !foundPaused {
		t.Fatalf("Attention = %+v, want crew_paused with lift_pause on desk", att)
	}

	lifted, err := bench.crews.LiftCrewAbsences(ctx, crewID, bench.now.Add(time.Minute))
	if err != nil || !lifted {
		t.Fatalf("LiftCrewAbsences = (%v, %v)", lifted, err)
	}
	// Concurrent RemoveIfUnlifted must preserve the lifted absence row.
	if _, resumedAfterLift, err := bench.crews.ApplyCrewAbsenceDiff(ctx, crewID, domain.CrewPauseDiff{RemoveIfUnlifted: []domain.SeatKey{"desk"}}); err != nil || resumedAfterLift {
		t.Fatalf("RemoveIfUnlifted after lift = (resumed=%v, err=%v)", resumedAfterLift, err)
	}
	atWork, err = bench.crews.GetCrewAtWork(ctx, bench.user, crewID)
	if err != nil || atWork.IsPaused() || len(atWork.Absences) != 1 || !atWork.Absences[0].PauseLifted {
		t.Fatalf("after lift GetCrewAtWork = %+v, %v", atWork, err)
	}

	nowManual := bench.now.Add(2 * time.Minute)
	if err := bench.crews.SetCrewManualPause(ctx, crewID, &nowManual, "lead"); err != nil {
		t.Fatalf("SetCrewManualPause: %v", err)
	}
	work, _, err = obs.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil || !work.Situation.PausedManually {
		t.Fatalf("ReadCrewWork manual pause = (%v, %v)", work.Situation.PausedManually, err)
	}
	if err := bench.crews.SetCrewManualPause(ctx, crewID, nil, ""); err != nil {
		t.Fatalf("clear manual pause: %v", err)
	}
	work, _, err = obs.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil || work.Situation.PausedManually {
		t.Fatalf("ReadCrewWork after resume = (%v, %v)", work.Situation.PausedManually, err)
	}
}
