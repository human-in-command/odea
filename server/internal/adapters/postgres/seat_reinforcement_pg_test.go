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
	"odea/shared/apiv3"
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
					{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent, WokenByAll: true},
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
	var instID int64
	if err := bench.pool.QueryRow(bench.ctx, `SELECT id FROM installations WHERE machine_id = $1 AND tool = 'claude-code' LIMIT 1`, bench.machine).Scan(&instID); err != nil {
		instID = bench.id(`INSERT INTO installations (machine_id, tool) VALUES ($1, 'claude-code') RETURNING id`, bench.machine)
	}
	act, err := bench.launches().CreateAction(bench.ctx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: &instID,
		RequesterKind:        domain.RequesterKindOperator,
		RequesterHandle:      domain.SystemEventActorName,
		State:                domain.ActionStateRequested,
		Parameters:           []byte(`{"tool":"claude-code","role":"Technical"}`),
		RequestedAt:          bench.now,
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
	var wokenByAll, wokenForSeat bool
	if err := bench.pool.QueryRow(ctx, `SELECT woken_by_all, woken_for_seat FROM thread_participants WHERE session_id = $1 AND thread_id = $2`, reinforcement, standing).Scan(&wokenByAll, &wokenForSeat); err != nil {
		t.Fatalf("read standing wake flags: %v", err)
	}
	if wokenByAll || !wokenForSeat {
		t.Errorf("standing wake flags = (woken_by_all=%t, woken_for_seat=%t), want (false, true)", wokenByAll, wokenForSeat)
	}
	pending, err := bench.launches().ListSessionsMaybePending(ctx, []runtimeports.DeliveryProbe{
		{SessionID: reinforcement, AgentID: bench.claude, AfterMsgID: 0, AfterBCID: 0},
	})
	if err != nil || !pending[reinforcement] {
		t.Errorf("reinforcement should be pending delivery for calling request: pending=%+v, err=%v", pending, err)
	}
	items, err := bench.launches().FetchUndeliveredItems(ctx, domain.DeliverySessionState{
		SessionID: reinforcement, AgentID: bench.claude, MachineID: bench.machine, OwnerUserID: bench.user, WakeMode: domain.WakeModePush,
	}, 0, 0, 20)
	if err != nil || !slices.ContainsFunc(items, func(item domain.DeliveryItem) bool { return item.MessageID == calling }) {
		t.Errorf("FetchUndeliveredItems must deliver calling request %d despite woken_by_all=false: items=%+v, err=%v", calling, items, err)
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
	crew := bench.validatedBlockingCrew(reinforcementPlan(1, 5))
	standing := bench.standing(crew)
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "lead", lead)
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

	pgExec(t, ctx, bench.pool, `UPDATE request_statuses SET done_at = $2, result = 'done' WHERE message_id = $1`, calling, bench.now)

	candidates, err := bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil || len(candidates) != 1 {
		t.Fatalf("idle candidates = (%+v, %v), want 1", candidates, err)
	}
	if candidates[0].SessionID != reinforcement || candidates[0].HasOpenRequest || candidates[0].HasActiveThread || candidates[0].IdleSince != nil {
		t.Errorf("standing-only idle candidate = %+v", candidates[0])
	}

	mark := bench.now
	if err := bench.crews.SetReinforcementIdleSince(ctx, candidates[0].HoldID, &mark); err != nil {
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

	pgExec(t, ctx, bench.pool, `INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id) VALUES ($1, 'claude-code', '', $2, 'test-std')`, bench.user, domain.StandardRank)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET model = 'test-std' WHERE id = $1`, reinforcement)
	later := bench.now.Add(5 * time.Minute)
	if _, err := bench.sessionRepo().CloseSession(ctx, reinforcement, apiv3.SessionEndSessionLeft, later); err != nil {
		t.Fatalf("close reinforcement involuntarily: %v", err)
	}
	returned := bench.resume(reinforcement, "cc222", later.Add(time.Minute))
	afterReturn, err := bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil || !slices.ContainsFunc(afterReturn, func(item domain.ReinforcementIdleCandidate) bool {
		return item.SessionID == returned && item.Seat == "desk"
	}) {
		t.Fatalf("involuntary return on same seat must stay tracked: %+v, %v", afterReturn, err)
	}
	holdsAfterReturn, err := bench.crews.ListSeatHolds(ctx, bench.user, crew)
	if err != nil || !slices.ContainsFunc(holdsAfterReturn, func(hold domain.SeatHold) bool {
		return hold.SessionID != nil && *hold.SessionID == returned && hold.EndedAt == nil &&
			hold.StructureOrigin != nil && hold.StructureOrigin.Constraint == string(domain.SeatConstraintReinforcement)
	}) {
		t.Errorf("ListSeatHolds after involuntary return lost structure origin: %+v, %v", holdsAfterReturn, err)
	}

	var returnedHoldID int64
	for _, item := range afterReturn {
		if item.SessionID == returned {
			returnedHoldID = item.HoldID
		}
	}
	if err := bench.crews.EndSeatHold(ctx, bench.user, returnedHoldID, domain.SeatHoldFreedByOwner, later.Add(2*time.Minute)); err != nil {
		t.Fatalf("free reinforcement hold by owner: %v", err)
	}
	bench.hold(crew, "desk", returned)
	afterOwnerRehold, err := bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil {
		t.Fatalf("idle candidates after owner re-hold: %v", err)
	}
	if slices.ContainsFunc(afterOwnerRehold, func(item domain.ReinforcementIdleCandidate) bool { return item.SessionID == returned }) {
		t.Errorf("reinforcement freed and placed back by owner must not be auto-stopped: %+v", afterOwnerRehold)
	}

	launchedFrom := func(launcher int64, code string) (int64, int64) {
		t.Helper()
		action := bench.launchedBy(launcher)
		if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{ActionID: action, LauncherSessionID: launcher, Seat: "desk"}, bench.now); err != nil {
			t.Fatalf("launch %s into desk: %v", code, err)
		}
		return action, bench.arrive(action, code)
	}
	colleagueAction, colleague := launchedFrom(desk, "ddddd")
	pgExec(t, ctx, bench.pool, `UPDATE actions SET target_session_id = $2, result_session_id = $2, state = 'done', finished_at = $3 WHERE id = $1`, colleagueAction, colleague, bench.now)
	leadAction, fromLead := launchedFrom(lead, "eeee1")
	pgExec(t, ctx, bench.pool, `UPDATE actions SET target_session_id = $2, result_session_id = $2, state = 'done', finished_at = $3 WHERE id = $1`, leadAction, fromLead, bench.now)
	ownerAct := bench.ownerAction()
	if _, err := bench.ownerLaunch(crew, ownerAct, "desk"); err != nil {
		t.Fatalf("owner launch into desk: %v", err)
	}
	fromOwner := bench.arrive(ownerAct, "ffff1")
	pgExec(t, ctx, bench.pool, `UPDATE actions SET target_session_id = $2, result_session_id = $2, state = 'done', finished_at = $3 WHERE id = $1`, ownerAct, fromOwner, bench.now)

	withColleague, err := bench.crews.ListReinforcementIdleCandidates(ctx, crew, bench.now.Add(-10*time.Minute))
	if err != nil {
		t.Fatalf("idle candidates with colleague, lead, and owner launches: %v", err)
	}
	if !slices.ContainsFunc(withColleague, func(item domain.ReinforcementIdleCandidate) bool {
		return item.SessionID == colleague && item.Seat == "desk"
	}) {
		t.Errorf("same-seat colleague must be tracked for idle stop: %+v", withColleague)
	}
	if slices.ContainsFunc(withColleague, func(item domain.ReinforcementIdleCandidate) bool {
		return item.SessionID == fromLead || item.SessionID == fromOwner
	}) {
		t.Errorf("sessions launched by lead or owner must not be auto-stopped: %+v", withColleague)
	}
	if colOrigins, err := bench.crews.ListSessionLaunchOrigins(ctx, []int64{colleague}, 0); err != nil || len(colOrigins) != 0 {
		t.Errorf("same-seat colleague must not carry structure origin: %+v, %v", colOrigins, err)
	}
}

func TestSeatReinforcementLinkedThreadReadsFromAndTeamTemplatePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.validatedBlockingCrew(reinforcementPlan(1, 4))
	standing := bench.standing(crew)
	desk := bench.declare("bbbbb")
	bench.hold(crew, "desk", desk)

	beforeLink := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, 'before link', $4) RETURNING id`, standing, bench.user, bench.gemini, bench.now.Add(-time.Hour))
	pgExec(t, ctx, bench.pool, `UPDATE crew_threads SET linked_at = $2 WHERE crew_id = $1 AND thread_id = $3`, crew, bench.now.Add(-10*time.Minute), standing)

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
		t.Fatalf("reserve reinforcement for linked thread: %v", err)
	}
	reinforcement := bench.arrive(actionID, "ccccc")
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, reinforcement, actionID)
	if err := bench.launches().EnterSeatThreads(ctx, reinforcement, bench.now); err != nil {
		t.Fatalf("enter linked standing thread: %v", err)
	}

	bench.openAt("linked thread calling request handed", calling, reinforcement, true)
	var readsFrom, receipt int64
	if err := bench.pool.QueryRow(ctx, `SELECT reads_from FROM thread_participants WHERE session_id = $1 AND thread_id = $2`, reinforcement, standing).Scan(&readsFrom); err != nil {
		t.Fatalf("read linked thread reads_from: %v", err)
	}
	if readsFrom != calling || readsFrom <= beforeLink || readsFrom == 0 {
		t.Errorf("linked thread reads_from = %d, want %d (> pre-link %d and non-zero)", readsFrom, calling, beforeLink)
	}
	if err := bench.pool.QueryRow(ctx, `SELECT received_upto FROM thread_receipts WHERE session_id = $1 AND thread_id = $2`, reinforcement, standing).Scan(&receipt); err != nil {
		t.Fatalf("read linked thread receipt: %v", err)
	}
	if receipt >= calling {
		t.Errorf("linked thread receipt = %d, want < %d", receipt, calling)
	}
	pending, err := bench.launches().ListSessionsMaybePending(ctx, []runtimeports.DeliveryProbe{
		{SessionID: reinforcement, AgentID: bench.claude, AfterMsgID: 0, AfterBCID: 0},
	})
	if err != nil || !pending[reinforcement] {
		t.Errorf("reinforcement should be pending on linked thread: pending=%+v, err=%v", pending, err)
	}

	orgID := bench.id(`INSERT INTO organizations (name) VALUES ('Support Org') RETURNING id`)
	teamID := bench.id(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Support Team') RETURNING id`, orgID)
	pgExec(t, ctx, bench.pool, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, bench.user)
	teamThread := bench.id(`INSERT INTO threads (subject, created_by, scope, team_id) VALUES ('Ticket', $1, 'team', $2) RETURNING id`, bench.claude, teamID)
	var structureID int64
	if err := bench.pool.QueryRow(ctx, `SELECT structure_id FROM crews WHERE id = $1`, crew).Scan(&structureID); err != nil {
		t.Fatalf("read structure_id: %v", err)
	}
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		VALUES ($1, $2, $3, 1, 'template', 'ticket', 'desk')`, teamThread, crew, structureID)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		teamThread, bench.claude, desk, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_agent_grants (thread_id, agent_id, granted_by, granted_at) VALUES ($1, $2, $3, $4)`,
		teamThread, bench.claude, bench.user, bench.now)

	bench.asked(teamThread, nil, desk)
	teamCalling := bench.asked(teamThread, nil, desk)
	teamAction := bench.odeaReinforcementAction()
	if _, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
		ActionID:      teamAction,
		OwnerUserID:   bench.user,
		CrewID:        crew,
		Seat:          "desk",
		Reinforcement: &domain.ReinforcementLaunch{CallingRequestID: &teamCalling},
	}, bench.now); err != nil {
		t.Fatalf("reserve reinforcement for team template thread: %v", err)
	}
	secondAgent := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'codex', 'codex', '') RETURNING id`, bench.machine)
	createdSecond, err := bench.sessionRepo().CreateSession(ctx, domain.Session{
		AgentID: secondAgent, Code: "ddddd", Adapter: "codex", WakeMode: domain.WakeModePush,
		StartedAt: bench.now, LastSeenAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create second agent session: %v", err)
	}
	teamReinforcement := createdSecond.ID
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, teamAction, teamReinforcement, bench.now); err != nil || arrival.Lost {
		t.Fatalf("seat second agent reinforcement: %+v, %v", arrival, err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, teamReinforcement, teamAction)
	if err := bench.launches().EnterSeatThreads(ctx, teamReinforcement, bench.now); err != nil {
		t.Fatalf("enter team template thread: %v", err)
	}

	bench.openAt("team template calling request handed", teamCalling, teamReinforcement, true)
	bench.openAt("team template former holder relieved", teamCalling, desk, false)
	if got := bench.id(`SELECT reads_from FROM thread_participants WHERE session_id = $1 AND thread_id = $2`, teamReinforcement, teamThread); got != teamCalling {
		t.Errorf("team template reads_from = %d, want %d", got, teamCalling)
	}
	if grants := bench.id(`SELECT count(*) FROM thread_agent_grants WHERE thread_id = $1 AND agent_id = $2 AND revoked_at IS NULL`, teamThread, secondAgent); grants != 1 {
		t.Errorf("team template active grant for second agent = %d, want 1", grants)
	}
	if got := bench.id(`SELECT received_upto FROM thread_receipts WHERE session_id = $1 AND thread_id = $2`, teamReinforcement, teamThread); got >= teamCalling {
		t.Errorf("team template receipt = %d, want < %d", got, teamCalling)
	}

	thirdAgent := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'opencode', 'opencode', '') RETURNING id`, bench.machine)
	createdThird, err := bench.sessionRepo().CreateSession(ctx, domain.Session{
		AgentID: thirdAgent, Code: "eeeee", Adapter: "opencode", WakeMode: domain.WakeModePush,
		StartedAt: bench.now, LastSeenAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create third agent session: %v", err)
	}
	thirdSession := createdThird.ID
	bench.hold(crew, "desk", thirdSession)
	revokedCalling := bench.asked(teamThread, nil, desk)
	pgExec(t, ctx, bench.pool, `UPDATE thread_agent_grants SET revoked_at = $3 WHERE thread_id = $1 AND agent_id = $2 AND revoked_at IS NULL`, teamThread, bench.claude, bench.now)
	pass := domain.SeatRequestPass{
		OwnerUserID: bench.user, MessageIDs: []int64{revokedCalling}, FromSessions: []int64{desk}, ToSession: thirdSession,
	}
	passes := func(reason string, want []int64, wantGrants int64) {
		t.Helper()
		if passed, err := bench.crews.PassRequests(ctx, pass, bench.now); err != nil || !slices.Equal(passed, want) {
			t.Errorf("%s: passed = %v, %v, want %v", reason, passed, err, want)
		}
		if grants := bench.id(`SELECT count(*) FROM thread_agent_grants WHERE thread_id = $1 AND agent_id = $2`, teamThread, thirdAgent); grants != wantGrants {
			t.Errorf("%s: %d grants for the third agent, want %d", reason, grants, wantGrants)
		}
	}
	passes("revoked sender grant", nil, 0)

	pgExec(t, ctx, bench.pool, `INSERT INTO thread_agent_grants (thread_id, agent_id, granted_by, granted_at) VALUES ($1, $2, $3, $4)`,
		teamThread, bench.claude, bench.user, bench.now)
	pgExec(t, ctx, bench.pool, `INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'guest')`, orgID, bench.user)
	passes("owner who became a guest", nil, 0)

	pgExec(t, ctx, bench.pool, `DELETE FROM memberships WHERE organization_id = $1 AND user_id = $2`, orgID, bench.user)
	pgExec(t, ctx, bench.pool, `DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`, teamID, bench.user)
	passes("owner removed from the team", nil, 0)

	pgExec(t, ctx, bench.pool, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, bench.user)
	passes("owner back in the team", []int64{revokedCalling}, 1)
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

	validatedStructure := bench.create(reinforcementPlan(1, 3), nil)
	pgExec(t, ctx, bench.pool, `UPDATE structure_versions SET validated_at = $2 WHERE structure_id = $1 AND number = 1`, validatedStructure, bench.now)
	observeCrew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: validatedStructure, Version: 1, Name: "Observe Crew", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create observe crew: %v", err)
	}
	obsDesk := bench.declare("eeeee")
	bench.hold(observeCrew, "desk", obsDesk)
	obsThread := bench.personal()
	bench.asked(obsThread, nil, obsDesk)
	calling := bench.asked(obsThread, nil, obsDesk)
	obsWork, ok, err := obs.ReadCrewWork(ctx, observeCrew, domain.AskedGesture{})
	if err != nil || !ok || !obsWork.IsValidated {
		t.Fatalf("observe crew work = (ok=%t, validated=%t, err=%v)", ok, obsWork.IsValidated, err)
	}
	obsAwaited, err := bench.crews.ListAwaitedRequests(ctx, observeCrew)
	if err != nil {
		t.Fatalf("list observe awaited: %v", err)
	}
	decisions := obsWork.SeatReinforcements(obsAwaited, nil)
	if len(decisions) != 1 || decisions[0].Step != domain.ReinforcementStepObserve {
		t.Fatalf("observe decisions = %+v, want observe", decisions)
	}
	recorded, err := bench.crews.RecordReinforcementObservation(ctx, decisions[0].Observation(obsWork, bench.now), calling)
	if err != nil || !recorded {
		t.Fatalf("first observe record = (%t, %v), want (true, nil)", recorded, err)
	}
	recordedAgain, err := bench.crews.RecordReinforcementObservation(ctx, decisions[0].Observation(obsWork, bench.now), calling)
	if err != nil || recordedAgain {
		t.Fatalf("duplicate observe record = (%t, %v), want (false, nil)", recordedAgain, err)
	}
	if count := bench.id(`SELECT count(*) FROM structure_observations WHERE crew_id = $1 AND gesture = 'launch_session' AND verdict = 'yes' AND reason = 'foreseen' AND seat_constraint = 'reinforce_at' AND author_party = 'seat' AND author_seat_key = 'desk'`, observeCrew); count != 1 {
		t.Errorf("recorded observe rows = %d, want 1", count)
	}
}
