package postgres_test

import (
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

func TestSelfWakeupFollowsLineageMergePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	pred, succ, other := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	shared := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, pred)
	own := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, succ)
	if shared == 0 || own == 0 || shared == own {
		t.Fatalf("unexpected initial lineages: pred=%d succ=%d", shared, own)
	}

	thread := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Self wake handoff', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, succ, bench.now, bench.user)
	for _, s := range []int64{pred, succ, other} {
		pgExec(t, ctx, bench.pool, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, thread, bench.claude, s, bench.now)
	}

	due := bench.now.Add(10 * time.Minute)
	active, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID:        thread,
		Body:            "Active self wake",
		FirstFireAt:     due,
		EndsAt:          &due,
		NextFireAt:      &due,
		SetByAgent:      bench.claude,
		SetBySession:    &succ,
		SetAt:           bench.now,
		TargetLineageID: &own,
	})
	if err != nil {
		t.Fatalf("create active wakeup: %v", err)
	}
	ended, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID:        thread,
		Body:            "Ended self wake",
		FirstFireAt:     due,
		EndsAt:          &due,
		NextFireAt:      &due,
		SetByAgent:      bench.claude,
		SetBySession:    &succ,
		SetAt:           bench.now,
		TargetLineageID: &own,
	})
	if err != nil {
		t.Fatalf("create ended wakeup: %v", err)
	}
	pgExec(t, ctx, bench.pool, `
		UPDATE wakeups SET state = 'done', next_fire_at = NULL, finished_at = $2 WHERE id = $1
	`, ended.ID, bench.now)

	pgExec(t, ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, pred, bench.now)
	bench.handOver(pred, succ)

	if got := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, succ); got != shared {
		t.Fatalf("successor lineage = %d, want %d", got, shared)
	}
	if left := bench.id(`SELECT count(*) FROM session_lineages WHERE id = $1`, own); left != 0 {
		t.Fatalf("old lineage %d still exists (%d rows)", own, left)
	}
	for _, wID := range []int64{active.ID, ended.ID} {
		if target := bench.id(`SELECT COALESCE(target_lineage_id, 0) FROM wakeups WHERE id = $1`, wID); target != shared {
			t.Fatalf("wakeup %d target_lineage_id = %d, want %d", wID, target, shared)
		}
	}

	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	claimed, err := worker.ClaimDueWakeups(ctx, due, 10)
	if err != nil {
		t.Fatalf("ClaimDueWakeups: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != active.ID {
		t.Fatalf("claimed = %+v, want only active wakeup %d", claimed, active.ID)
	}
	rec, err := worker.ResolveWakeupRecipients(ctx, claimed[0])
	if err != nil {
		t.Fatalf("ResolveWakeupRecipients: %v", err)
	}
	want := []workerports.WakeupRecipientTarget{{SessionID: succ, LineageID: shared}}
	if !rec.Targeted || len(rec.Targets) != 1 || rec.Targets[0] != want[0] {
		t.Fatalf("recipients = %+v, want Targeted=true Targets=%+v", rec, want)
	}
}

func TestCreditDoesNotRelaunchUntargetedSessionForWakePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	targeted := bench.declare("aaaaa")
	other := bench.declare("bbbbb")
	targetedLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, targeted)

	thread := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Credit wake filter', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, targeted, bench.now, bench.user)
	for _, s := range []int64{targeted, other} {
		pgExec(t, ctx, bench.pool, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, thread, bench.claude, s, bench.now)
	}

	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	wakeEvent, evBytes, err := domain.EncodeStoredWake(domain.WakeEvent{
		HasNumber: true,
		Number:    1,
		Seats:     []domain.SeatKey{"desk"},
		Text:      "Wake desk only",
		What:      domain.WakeWhatOccurrence,
	}, []int64{targetedLineage})
	if err != nil {
		t.Fatalf("encode targeted wake: %v", err)
	}
	if _, _, err := worker.InsertSystemMessage(ctx, thread, "Wake-up #1: Wake desk only", wakeEvent, evBytes, nil, nil, bench.now.Add(time.Minute)); err != nil {
		t.Fatalf("insert targeted wake: %v", err)
	}

	sessions, err := worker.ListOpenCreditSessions(ctx, bench.user, bench.now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListOpenCreditSessions: %v", err)
	}
	byID := make(map[int64]workerports.CreditSession, len(sessions))
	for _, cs := range sessions {
		byID[cs.SessionID] = cs
	}
	if byID[targeted].WaitingSince == nil || len(byID[targeted].WaitingThreadIDs) != 1 || byID[targeted].WaitingThreadIDs[0] != thread {
		t.Fatalf("targeted session should wait on thread %d, got %+v", thread, byID[targeted])
	}
	if byID[other].WaitingSince != nil || len(byID[other].WaitingThreadIDs) != 0 {
		t.Fatalf("untargeted session must not wait on targeted wake, got %+v", byID[other])
	}

	held, err := worker.ListHeldMessages(ctx, bench.user, bench.now)
	if err != nil {
		t.Fatalf("ListHeldMessages: %v", err)
	}
	if _, ok := held[targeted]; !ok {
		t.Fatalf("targeted session missing from held messages: %+v", held)
	}
	if _, ok := held[other]; ok {
		t.Fatalf("untargeted session must not have held message for targeted wake: %+v", held[other])
	}
}

func TestSeatWakeupSelectsOldestHolderOnSameSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	older := bench.declare("aaaaa")
	newer := bench.declare("bbbbb")
	olderLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, older)
	newerLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, newer)

	structure := bench.create(supportPlan("Greet"), nil)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	thread := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Standing daily', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, older, bench.now, bench.user)
	pgExec(t, ctx, bench.pool, `
		INSERT INTO crew_threads (crew_id, structure_id, version_number, plan_object, plan_key, thread_id)
		VALUES ($1, $2, 1, 'thread', 'daily', $3)
	`, crew, structure, thread)
	for _, s := range []int64{older, newer} {
		pgExec(t, ctx, bench.pool, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, thread, bench.claude, s, bench.now)
	}
	pgExec(t, ctx, bench.pool, `
		INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		VALUES ($1, 'desk', $2, $4), ($1, 'desk', $3, $5)
	`, crew, newerLineage, olderLineage, bench.now.Add(time.Minute), bench.now)

	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	rec, err := worker.ResolveWakeupRecipients(ctx, workerports.WakeupRow{
		ThreadID:     thread,
		TargetCrewID: &crew,
		TargetSeats:  []domain.SeatKey{"desk", "billing"},
	})
	if err != nil {
		t.Fatalf("ResolveWakeupRecipients seat: %v", err)
	}
	want := []workerports.WakeupRecipientTarget{{SessionID: older, LineageID: olderLineage}}
	if !rec.Targeted || !slices.Equal(rec.Targets, want) || !slices.Equal(rec.EmptySeats, []domain.SeatKey{"billing"}) {
		t.Fatalf("seat recipients = %+v, want older holder %+v and empty [billing]", rec, want)
	}
}

func TestUntargetedWakeupRecipientsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	older := bench.declare("aaaaa")
	newer := bench.declare("bbbbb")
	unseated := bench.declare("ccccc")
	olderLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, older)
	newerLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, newer)
	unseatedLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, unseated)

	plainThread := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Plain thread', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, older, bench.now, bench.user)
	for _, s := range []int64{older, newer} {
		pgExec(t, ctx, bench.pool, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, plainThread, bench.claude, s, bench.now)
	}
	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	plainRec, err := worker.ResolveWakeupRecipients(ctx, workerports.WakeupRow{ThreadID: plainThread})
	if err != nil {
		t.Fatalf("plain ResolveWakeupRecipients: %v", err)
	}
	wantPlain := []workerports.WakeupRecipientTarget{
		{SessionID: older, LineageID: olderLineage},
		{SessionID: newer, LineageID: newerLineage},
	}
	if plainRec.Targeted || !slices.Equal(plainRec.Targets, wantPlain) {
		t.Fatalf("plain recipients = %+v, want %+v", plainRec, wantPlain)
	}

	structure := bench.create(supportPlan("Greet"), nil)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	standing := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Standing', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, older, bench.now, bench.user)
	pgExec(t, ctx, bench.pool, `
		INSERT INTO crew_threads (crew_id, structure_id, version_number, plan_object, plan_key, thread_id)
		VALUES ($1, $2, 1, 'thread', 'daily', $3)
	`, crew, structure, standing)
	for _, s := range []int64{older, newer, unseated} {
		pgExec(t, ctx, bench.pool, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, standing, bench.claude, s, bench.now)
	}
	pgExec(t, ctx, bench.pool, `
		INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		VALUES ($1, 'desk', $2, $4), ($1, 'desk', $3, $5)
	`, crew, newerLineage, olderLineage, bench.now.Add(time.Minute), bench.now)

	standingRec, err := worker.ResolveWakeupRecipients(ctx, workerports.WakeupRow{ThreadID: standing})
	if err != nil {
		t.Fatalf("standing ResolveWakeupRecipients: %v", err)
	}
	wantStanding := []workerports.WakeupRecipientTarget{
		{SessionID: older, LineageID: olderLineage},
		{SessionID: unseated, LineageID: unseatedLineage},
	}
	if !standingRec.Targeted || !slices.Equal(standingRec.Targets, wantStanding) {
		t.Fatalf("standing recipients = %+v, want %+v", standingRec, wantStanding)
	}
}

func TestWakeupDuringLaunchHandoffPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	pred := bench.declare("aaaaa")
	other := bench.declare("bbbbb")
	predLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, pred)
	otherLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, other)

	structure := bench.create(supportPlan("Greet"), nil)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	nonStanding := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Adhoc crew thread', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, pred, bench.now, bench.user)
	standing := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Standing launch', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, pred, bench.now, bench.user)
	pgExec(t, ctx, bench.pool, `
		INSERT INTO crew_threads (crew_id, structure_id, version_number, plan_object, plan_key, thread_id)
		VALUES ($1, $2, 1, 'thread', 'daily', $3)
	`, crew, structure, standing)
	for _, th := range []int64{nonStanding, standing} {
		for _, s := range []int64{pred, other} {
			pgExec(t, ctx, bench.pool, `
				INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
				VALUES ($1, $2, $3, 'member', $4)
			`, th, bench.claude, s, bench.now)
		}
	}
	pgExec(t, ctx, bench.pool, `
		INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at) VALUES ($1, 'desk', $2, $3)
	`, crew, predLineage, bench.now)

	pgExec(t, ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, pred, bench.now)
	due := bench.now.Add(time.Hour)
	handoff, err := postgres.NewOrchestrationRepo(bench.pool).CreateHandoff(ctx, domain.Handoff{
		SessionID: pred, AgentID: bench.claude, State: domain.HandoffStateLaunch,
		RequesterKind: "human", RequesterHandle: "alice", OwnerUserID: &bench.user,
		HandoffNote: "note", RequestedAt: bench.now, DueAt: &due, TriggerKind: "manual",
	})
	if err != nil {
		t.Fatalf("create launch handoff: %v", err)
	}

	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	wantPred := []workerports.WakeupRecipientTarget{{SessionID: pred, LineageID: predLineage}}

	selfRec, err := worker.ResolveWakeupRecipients(ctx, workerports.WakeupRow{ThreadID: nonStanding, TargetLineageID: &predLineage})
	if err != nil || !selfRec.Targeted || !slices.Equal(selfRec.Targets, wantPred) {
		t.Fatalf("self launch recipients = %+v, err=%v, want %+v", selfRec, err, wantPred)
	}
	seatRec, err := worker.ResolveWakeupRecipients(ctx, workerports.WakeupRow{ThreadID: nonStanding, TargetCrewID: &crew, TargetSeats: []domain.SeatKey{"desk"}})
	if err != nil || !seatRec.Targeted || !slices.Equal(seatRec.Targets, wantPred) {
		t.Fatalf("non-standing seat launch recipients = %+v, err=%v, want %+v", seatRec, err, wantPred)
	}

	pgExec(t, ctx, bench.pool, `UPDATE seat_holds SET ended_at = $2, end_reason = 'freed_by_owner' WHERE crew_id = $1 AND lineage_id = $3`, crew, bench.now, predLineage)
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at) VALUES ($1, 'desk', $2, $3)`, crew, otherLineage, bench.now)
	unseatedRec, err := worker.ResolveWakeupRecipients(ctx, workerports.WakeupRow{ThreadID: standing})
	if err != nil || !unseatedRec.Targeted || len(unseatedRec.Targets) != 2 || !slices.Contains(unseatedRec.Targets, wantPred[0]) {
		t.Fatalf("standing unseated launch recipients = %+v, err=%v, want %+v included", unseatedRec, err, wantPred[0])
	}

	wakeEvent, evBytes, err := domain.EncodeStoredWake(domain.WakeEvent{
		HasNumber: true, Number: 1, Self: true, Text: "Launch ring", What: domain.WakeWhatOccurrence,
	}, []int64{predLineage})
	if err != nil {
		t.Fatalf("encode launch wake: %v", err)
	}
	if _, _, err := worker.InsertSystemMessage(ctx, nonStanding, "Wake-up #1: Launch ring", wakeEvent, evBytes, nil, nil, bench.now.Add(time.Minute)); err != nil {
		t.Fatalf("insert launch wake: %v", err)
	}

	succ := bench.declare("ccccc")
	bench.attach(handoff.ID, pred, succ)
	orch := postgres.NewOrchestrationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	succItems, err := orch.FetchUndeliveredItems(ctx, domain.DeliverySessionState{SessionID: succ, AgentID: bench.claude}, 0, 0, 20)
	if err != nil {
		t.Fatalf("fetch successor items: %v", err)
	}
	var foundSucc, succQuiet bool
	for _, item := range succItems {
		if item.Content == "Wake-up #1: Launch ring" {
			foundSucc, succQuiet = true, item.Quiet
		}
	}
	if !foundSucc || succQuiet {
		t.Fatalf("successor items = %+v, want non-quiet Wake-up #1", succItems)
	}
	otherItems, err := orch.FetchUndeliveredItems(ctx, domain.DeliverySessionState{SessionID: other, AgentID: bench.claude}, 0, 0, 20)
	if err != nil {
		t.Fatalf("fetch other items: %v", err)
	}
	var foundOther, otherQuiet bool
	for _, item := range otherItems {
		if item.Content == "Wake-up #1: Launch ring" {
			foundOther, otherQuiet = true, item.Quiet
		}
	}
	if !foundOther || !otherQuiet {
		t.Fatalf("untargeted other items = %+v, want quiet Wake-up #1", otherItems)
	}
}

func TestCreatePlanWakeupWithoutSeatsDropsCrewIDPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	sess := bench.declare("aaaaa")
	structure := bench.create(supportPlan("Greet"), nil)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	thread := bench.id(`
		INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ('Plan thread', $1, $2, $3, $3, 'personal', $4) RETURNING id
	`, bench.claude, sess, bench.now, bench.user)
	fireAt := bench.now.Add(time.Hour)
	msgRepo := postgres.NewMessagingRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	created, err := msgRepo.CreateWakeup(ctx, domain.Wakeup{
		ThreadID:     thread,
		Body:         "Untargeted plan reminder",
		FirstFireAt:  fireAt,
		NextFireAt:   &fireAt,
		SetAt:        bench.now,
		TargetCrewID: &crew,
		TargetSeats:  nil,
	})
	if err != nil {
		t.Fatalf("CreateWakeup without seats: %v", err)
	}
	if created.TargetCrewID != nil || len(created.TargetSeats) != 0 {
		t.Fatalf("created = %+v, want nil TargetCrewID and empty TargetSeats", created)
	}
}
