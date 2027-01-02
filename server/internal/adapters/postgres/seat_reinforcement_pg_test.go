package postgres_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	runtimeports "odea/server/internal/ports/runtime"
	workerports "odea/server/internal/ports/worker"
)

func reinforcementPlan(threshold, atMost int) domain.StructurePlan {
	return domain.StructurePlan{
		Seats: []domain.Seat{
			{
				Key:          "lead",
				Name:         "Lead",
				HeldBy:       domain.PlanCount{AtMost: 1},
				Levels:       domain.SeatLevels{Highest: domain.CognitiveLevelAdvanced},
				AnswerWithin: domain.PlanDuration(time.Hour),
				SessionsEnd:  domain.SeatSessionEndsWhenStopped,
			},
			{
				Key:          "desk",
				Name:         "Technical",
				Above:        "lead",
				HeldBy:       domain.PlanCount{AtMost: atMost},
				ReinforceAt:  &threshold,
				Levels:       domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelAdvanced},
				AnswerWithin: domain.PlanDuration(time.Hour),
				SessionsEnd:  domain.SeatSessionEndsWhenStopped,
			},
		},
		Threads: []domain.PlanThread{
			{
				Key:  "support",
				Name: "Support",
				Goal: "Handle incoming support requests",
				Participants: []domain.PlanParticipant{
					{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "lead", Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent},
				},
				End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
			},
		},
	}
}

func (bench *structureBench) validatedBlockingCrew(plan domain.StructurePlan) int64 {
	bench.t.Helper()
	structureID := bench.create(plan, nil)
	pgExec(bench.t, bench.ctx, bench.pool, `UPDATE structure_versions SET validated_at = $2 WHERE structure_id = $1 AND number = 1`, structureID, bench.now)
	view, err := bench.service().Install(bench.ctx, bench.owner(), structuresapp.CrewSetup{
		StructureID: structureID, Version: 1, Name: "Support Crew", Mode: domain.CrewBlocks,
	})
	if err != nil || len(view.Crews) != 1 {
		bench.t.Fatalf("install validated blocking crew: %+v, %v", view.Crews, err)
	}
	return view.Crews[0].ID
}

func (bench *structureBench) odeaReinforcementAction() int64 {
	bench.t.Helper()
	act, err := bench.launches().CreateAction(bench.ctx, domain.Action{
		Type:            domain.ActionTypeSessionSpawn,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: domain.SystemEventActorName,
		State:           domain.ActionStateRequested,
		Parameters:      []byte(`{"tool":"claude-code","role":"Technical"}`),
		RequestedAt:     bench.now,
	})
	if err != nil {
		bench.t.Fatalf("create reinforcement action: %v", err)
	}
	return act.ID
}

func TestSeatReinforcementReservationOriginAndConcurrencyPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.validatedBlockingCrew(reinforcementPlan(2, 2))
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", desk)
	thread := bench.personal()
	req1 := bench.asked(thread, nil, desk)
	req2 := bench.asked(thread, nil, desk)
	req3 := bench.asked(thread, nil, desk)
	_ = req1
	_ = req2

	if err := bench.crews.SaveReinforcementAlert(ctx, domain.ReinforcementAlert{
		CrewID: crew, Seat: "desk", Reason: domain.ReinforcementNoAgent, ToldAt: bench.now, ToldSessionID: &lead,
	}); err != nil {
		t.Fatalf("seed stale alert: %v", err)
	}

	firstAction := bench.odeaReinforcementAction()
	reserved, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      firstAction,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "desk",
		Reinforcement: &domain.ReinforcementLaunch{CallingRequestID: &req3},
	}, bench.now)
	if err != nil || reserved == nil || reserved.StructureOrigin == nil || reserved.StructureOrigin.Constraint != string(domain.SeatConstraintReinforcement) {
		t.Fatalf("first reinforcement reserve = (%+v, %v)", reserved, err)
	}
	if alert, err := bench.crews.GetReinforcementAlert(ctx, crew, "desk"); err != nil || alert != nil {
		t.Errorf("alert after successful reservation = (%+v, %v), want cleared", alert, err)
	}

	loadedAction, err := bench.launches().GetActionByID(ctx, firstAction)
	if err != nil || loadedAction.StructureOrigin == nil || loadedAction.StructureOrigin.CrewID != crew ||
		loadedAction.StructureOrigin.Key != "desk" || loadedAction.StructureOrigin.Constraint != string(domain.SeatConstraintReinforcement) {
		t.Fatalf("action structure origin before arrival = (%+v, %v)", loadedAction.StructureOrigin, err)
	}
	holds, err := bench.crews.ListSeatHolds(ctx, bench.user, crew)
	if err != nil {
		t.Fatalf("list seat holds: %v", err)
	}
	if !slices.ContainsFunc(holds, func(hold domain.SeatHold) bool {
		return hold.ActionID != nil && *hold.ActionID == firstAction && hold.StructureOrigin != nil && hold.StructureOrigin.Key == "desk"
	}) {
		t.Errorf("expected reserved seat hold to carry structure origin: %+v", holds)
	}

	claimed, err := bench.crews.ListClaimedCallingRequests(ctx, crew)
	if err != nil || !claimed[req3] {
		t.Errorf("claimed calling requests = (%+v, %v), want %d", claimed, err, req3)
	}

	dupAction := bench.odeaReinforcementAction()
	if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      dupAction,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "desk",
		Reinforcement: &domain.ReinforcementLaunch{CallingRequestID: &req3},
	}, bench.now); !errors.Is(err, domain.ErrReinforcementNotNeeded) {
		t.Errorf("concurrent peak reservation = %v, want ErrReinforcementNotNeeded", err)
	}

	bench.asked(thread, nil, desk)
	bench.asked(thread, nil, desk)
	fullAction := bench.odeaReinforcementAction()
	if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      fullAction,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "desk",
		Reinforcement: &domain.ReinforcementLaunch{},
	}, bench.now); !errors.Is(err, domain.ErrReinforcementNoPlace) {
		t.Errorf("over capacity reservation = %v, want ErrReinforcementNoPlace", err)
	}

	if done, err := bench.launches().FailSpawnAction(ctx, firstAction, []byte(`{"detail":"boom"}`), bench.now); err != nil || !done {
		t.Fatalf("fail first reinforcement action: %v, %v", done, err)
	}
	failedAction, err := bench.launches().GetActionByID(ctx, firstAction)
	if err != nil || failedAction.StructureOrigin == nil || failedAction.StructureOrigin.Key != "desk" {
		t.Errorf("failed reinforcement action lost structure origin: %+v, %v", failedAction.StructureOrigin, err)
	}

	retryAction := bench.odeaReinforcementAction()
	if err := bench.launches().RepeatSeatReservation(ctx, firstAction, retryAction, bench.now); err != nil {
		t.Fatalf("repeat seat reservation: %v", err)
	}
	retried, err := bench.launches().GetActionByID(ctx, retryAction)
	if err != nil || retried.StructureOrigin == nil || retried.StructureOrigin.Constraint != string(domain.SeatConstraintReinforcement) {
		t.Errorf("retry action structure origin = (%+v, %v)", retried.StructureOrigin, err)
	}

	colleagueAction, colleagueHold := bench.launchInto(desk, "desk")
	if colleagueHold == nil || colleagueHold.Seat != "desk" || colleagueHold.StructureOrigin != nil {
		t.Errorf("colleague launch should hold desk without structure origin: %+v", colleagueHold)
	}
	loadedColleague, err := bench.launches().GetActionByID(ctx, colleagueAction)
	if err != nil || loadedColleague.StructureOrigin != nil {
		t.Errorf("colleague action should not carry structure origin: %+v, %v", loadedColleague.StructureOrigin, err)
	}
}

func TestSeatReinforcementArrivalHandsCallingRequestAndScopesOriginPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.validatedBlockingCrew(reinforcementPlan(2, 3))
	standing := bench.standing(crew)
	lead, desk, outsider := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("zzzzz")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", desk)
	bench.asked(standing, nil, desk)
	bench.asked(standing, nil, desk)
	calling := bench.asked(standing, nil, desk)

	actionID := bench.odeaReinforcementAction()
	if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      actionID,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "desk",
		Reinforcement: &domain.ReinforcementLaunch{CallingRequestID: &calling},
	}, bench.now); err != nil {
		t.Fatalf("reserve reinforcement: %v", err)
	}

	reinforcement := bench.arrive(actionID, "ccccc")
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, reinforcement, actionID)
	if err := bench.launches().EnterSeatThreads(ctx, reinforcement, bench.now); err != nil {
		t.Fatalf("enter seat threads for reinforcement: %v", err)
	}

	bench.openAt("reinforcement receives calling request", calling, reinforcement, true)
	bench.openAt("former holder no longer owns calling request", calling, desk, false)

	var receipt int64
	if err := bench.pool.QueryRow(ctx, `SELECT received_upto FROM thread_receipts WHERE session_id = $1 AND thread_id = $2`, reinforcement, standing).Scan(&receipt); err != nil {
		t.Fatalf("read standing receipt: %v", err)
	}
	if receipt >= calling {
		t.Errorf("standing thread receipt = %d, must be < calling request %d", receipt, calling)
	}
	pending, err := bench.launches().ListSessionsMaybePending(ctx, []runtimeports.DeliveryProbe{
		{SessionID: reinforcement, AgentID: bench.claude, AfterMsgID: 0, AfterBCID: 0},
	})
	if err != nil || !pending[reinforcement] {
		t.Errorf("reinforcement should be pending delivery for calling request: pending=%+v, err=%v", pending, err)
	}
	bench.told(reinforcement, 1)
	bench.told(desk, 1)

	ownerReadings, err := bench.crews.ListSessionLaunchOrigins(ctx, []int64{reinforcement, desk}, 0)
	if err != nil {
		t.Fatalf("list origins for owner: %v", err)
	}
	if got := ownerReadings[reinforcement].ShownTo(bench.owner()); got == nil || got.Key != "desk" || got.Constraint != string(domain.SeatConstraintReinforcement) {
		t.Errorf("owner should see reinforcement origin: %+v", got)
	}
	if _, hasDesk := ownerReadings[desk]; hasDesk {
		t.Errorf("ordinary session should have no structure launch origin")
	}

	colleagueReadings, err := bench.crews.ListSessionLaunchOrigins(ctx, []int64{reinforcement}, desk)
	if err != nil {
		t.Fatalf("list origins for seated colleague: %v", err)
	}
	if got := colleagueReadings[reinforcement].ShownTo(bench.agent(desk)); got == nil || got.Key != "desk" {
		t.Errorf("seated colleague should see reinforcement origin: %+v", got)
	}

	outsiderReadings, err := bench.crews.ListSessionLaunchOrigins(ctx, []int64{reinforcement}, outsider)
	if err != nil {
		t.Fatalf("list origins for unseated session: %v", err)
	}
	if got := outsiderReadings[reinforcement].ShownTo(bench.agent(outsider)); got != nil {
		t.Errorf("unseated session must not see reinforcement origin: %+v", got)
	}
	if got := ownerReadings[reinforcement].ShownTo(domain.Actor{Kind: domain.ActorOperator, UserID: bench.stranger}); got != nil {
		t.Errorf("stranger must not see reinforcement origin: %+v", got)
	}
}

func TestSeatReinforcementIdleAndThreadlessExclusionPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.validatedBlockingCrew(reinforcementPlan(1, 3))
	standing := bench.standing(crew)
	desk := bench.declare("bbbbb")
	bench.hold(crew, "desk", desk)
	bench.asked(standing, nil, desk)
	calling := bench.asked(standing, nil, desk)

	actionID := bench.odeaReinforcementAction()
	if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      actionID,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "desk",
		Reinforcement: &domain.ReinforcementLaunch{CallingRequestID: &calling},
	}, bench.now); err != nil {
		t.Fatalf("reserve reinforcement: %v", err)
	}
	reinforcement := bench.arrive(actionID, "ccccc")
	pgExec(t, ctx, bench.pool, `UPDATE actions SET target_session_id = $2, result_session_id = $2, state = 'done', finished_at = $3 WHERE id = $1`, actionID, reinforcement, bench.now)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, reinforcement, actionID)
	if err := bench.launches().EnterSeatThreads(ctx, reinforcement, bench.now); err != nil {
		t.Fatalf("enter seat threads: %v", err)
	}

	pgExec(t, ctx, bench.pool, `UPDATE request_statuses SET done_at = $2 WHERE message_id = $1`, calling, bench.now)

	candidates, err := bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil || len(candidates) != 1 {
		t.Fatalf("idle candidates = (%+v, %v), want 1", candidates, err)
	}
	if candidates[0].SessionID != reinforcement || candidates[0].HasOpenRequest || candidates[0].HasActiveThread || candidates[0].IdleSince != nil {
		t.Errorf("standing-only idle candidate = %+v", candidates[0])
	}

	mark := bench.now
	if err := bench.crews.SetReinforcementIdleSince(ctx, actionID, &mark); err != nil {
		t.Fatalf("set idle_since: %v", err)
	}
	candidates, err = bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil || len(candidates) != 1 || candidates[0].IdleSince == nil || !candidates[0].IdleSince.Equal(mark) {
		t.Errorf("updated idle_since = %+v, %v", candidates, err)
	}

	extraThread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		extraThread, bench.claude, reinforcement, bench.now)
	candidates, err = bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil || len(candidates) != 1 || !candidates[0].HasActiveThread {
		t.Errorf("non-standing thread should keep reinforcement active: %+v, %v", candidates, err)
	}

	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'closed', closed_at = $2 WHERE id IN ($1, $3)`, standing, bench.now, extraThread)
	threadless, err := postgres.NewWorkerRepo(bench.pool).ListThreadlessSessions(ctx)
	if err != nil {
		t.Fatalf("list threadless sessions: %v", err)
	}
	if slices.ContainsFunc(threadless, func(item workerports.ThreadlessSession) bool { return item.SessionID == reinforcement }) {
		t.Errorf("active reinforcement session must be excluded from ListThreadlessSessions")
	}
}

func TestSeatReinforcementUnvalidatedAndObserveBlockedPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	unvalidatedStructure := bench.create(reinforcementPlan(1, 3), nil)
	unvalidatedCrew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: unvalidatedStructure, Version: 1, Name: "Draft Crew", Mode: domain.CrewBlocks, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create unvalidated crew: %v", err)
	}
	desk := bench.declare("bbbbb")
	bench.hold(unvalidatedCrew, "desk", desk)
	thread := bench.personal()
	bench.asked(thread, nil, desk)
	bench.asked(thread, nil, desk)

	obs := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	work, ok, err := obs.ReadCrewWork(ctx, unvalidatedCrew, domain.AskedGesture{})
	if err != nil || !ok || work.IsValidated {
		t.Fatalf("unvalidated crew work = (ok=%t, validated=%t, err=%v)", ok, work.IsValidated, err)
	}
	awaited, err := bench.crews.ListAwaitedRequests(ctx, unvalidatedCrew)
	if err != nil {
		t.Fatalf("list awaited: %v", err)
	}
	if got := work.SeatReinforcements(awaited, nil); len(got) != 0 {
		t.Errorf("unvalidated structure must not reinforce: %+v", got)
	}
}
