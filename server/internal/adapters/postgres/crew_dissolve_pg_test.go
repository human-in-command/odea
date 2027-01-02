package postgres_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestCrewCleanDissolutionAndLateAttachmentPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, stopped := bench.service(), &stoppedSessions{}
	service.SetSessionStopper(stopped)
	crew, lead := bench.install(ledPlan(true), nil), bench.declare("aaaaa")
	bench.hold(crew, "lead", lead)

	seatedAction, _ := bench.launchInto(lead, "desk")
	launchedSeated := bench.declare("bbbbb")
	if _, err := bench.launches().SeatLaunchedSession(ctx, seatedAction, launchedSeated, bench.now); err != nil {
		t.Fatalf("attach seated launch: %v", err)
	}

	helperAction, _ := bench.launchInto(lead, "")
	launchedHelper := bench.declare("ccccc")
	if _, err := bench.launches().SeatLaunchedSession(ctx, helperAction, launchedHelper, bench.now); err != nil {
		t.Fatalf("attach helper launch: %v", err)
	}

	inProgressAction, _ := bench.launchInto(lead, "desk")
	pgExec(t, ctx, bench.pool, `UPDATE actions SET state = 'in_progress' WHERE id = $1`, inProgressAction)

	unclaimedAction, _ := bench.launchInto(lead, "desk")

	standing := bench.standing(crew)
	linked := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Pre-existing', $1, 'personal', $2) RETURNING id`, bench.gemini, bench.user)
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, linked_at)
		SELECT $1, id, structure_id, version_number, 'thread', 'linked', $3 FROM crews WHERE id = $2`, linked, crew, bench.now)
	templateThread := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Incident', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat)
		SELECT $1, id, structure_id, version_number, 'template', 'incident', 'desk' FROM crews WHERE id = $2`, templateThread, crew)

	preview, err := service.RemovalPreview(ctx, bench.owner(), crew)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(preview.StoppingSessions) != 4 || len(preview.FreedSessions) != 1 ||
		len(preview.ClosingThreads) != 2 || len(preview.DetachedThreads) != 1 {
		t.Fatalf("preview = %+v", preview)
	}

	if _, err := service.Remove(ctx, bench.owner(), crew, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("dissolve: %v", err)
	}
	if state := bench.id(`SELECT count(*) FROM actions WHERE id = $1 AND state = 'cancelled'`, unclaimedAction); state != 1 {
		t.Errorf("unclaimed launch action %d was not cancelled", unclaimedAction)
	}
	if endedStopped := bench.id(`SELECT count(*) FROM seat_holds WHERE action_id = $1 AND ended_at IS NOT NULL AND end_reason = 'stopped'`, unclaimedAction); endedStopped != 1 {
		t.Errorf("unclaimed launch reservation %d was not ended with reason stopped", unclaimedAction)
	}
	if manualFreed := bench.id(`SELECT count(*) FROM seat_holds h JOIN sessions s ON s.lineage_id = h.lineage_id
		WHERE h.crew_id = $1 AND s.id = $2 AND h.ended_at IS NOT NULL AND h.end_reason = 'freed_by_owner' AND h.stops_since IS NULL`, crew, lead); manualFreed != 1 {
		t.Errorf("manual session %d was not cleanly freed", lead)
	}
	if stoppedCount := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL AND stops_since IS NOT NULL`, crew); stoppedCount != 3 {
		t.Errorf("stopping holds = %d, want 3 (seated, helper, in_progress)", stoppedCount)
	}

	lateArriving := bench.declare("ddddd")
	if _, err := bench.launches().SeatLaunchedSession(ctx, inProgressAction, lateArriving, bench.now); err != nil {
		t.Fatalf("late attach: %v", err)
	}

	for name, sid := range map[string]int64{"stopping": launchedSeated, "late": lateArriving} {
		if seat, err := bench.sessionRepo().GetWelcomeSeat(ctx, bench.user, sid); err != nil || seat != nil {
			t.Errorf("%s session %d GetWelcomeSeat = (%+v, %v), want (nil, nil)", name, sid, seat, err)
		}
		if caller, err := bench.crews.GetStructureCaller(ctx, bench.user, sid); err != nil || caller.CrewID != 0 || caller.Seat != "" {
			t.Errorf("%s session %d GetStructureCaller = (%+v, %v), want no crew/seat", name, sid, caller, err)
		}
		extraLaunch := bench.launch(sid)
		if hold, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{ActionID: extraLaunch, LauncherSessionID: sid, Seat: "desk"}, bench.now); err != nil || hold != nil {
			t.Errorf("%s session %d ReserveLaunchedSeat = (%+v, %v), want (nil, nil)", name, sid, hold, err)
		}
		if orphan := bench.id(`SELECT count(*) FROM seat_holds WHERE action_id = $1`, extraLaunch); orphan != 0 {
			t.Errorf("%s session %d created %d orphan seat_holds in dissolved crew", name, sid, orphan)
		}
	}

	if moved, err := service.RunWaitingChanges(ctx); err != nil || moved != 3 {
		t.Errorf("stopping worker = %d (%v), err %v, want 3", moved, stopped.ids, err)
	}
	for _, wantID := range []int64{launchedSeated, launchedHelper, lateArriving} {
		if !slices.Contains(stopped.ids, wantID) {
			t.Errorf("stopped %v missing session %d", stopped.ids, wantID)
		}
	}
	if slices.Contains(stopped.ids, lead) {
		t.Errorf("manual session %d must never be stopped", lead)
	}

	for name, threadID := range map[string]int64{"standing": standing, "template": templateThread} {
		got, err := bench.messages().GetThread(ctx, threadID)
		if err != nil || got.State != domain.ThreadStateClosed {
			t.Errorf("%s thread %d = %+v, %v, want closed", name, threadID, got, err)
		}
		msgs, _, err := bench.messages().ListMessages(ctx, domain.MessageFilter{ThreadID: threadID, Limit: 10})
		if err != nil {
			t.Fatalf("list messages of %s thread %d: %v", name, threadID, err)
		}
		foundDissolved := false
		for _, msg := range msgs {
			if msg.Content == "Thread closed: its crew was dissolved." {
				foundDissolved = true
			}
		}
		if !foundDissolved {
			t.Errorf("%s thread %d missing dissolution closing line, got %+v", name, threadID, msgs)
		}
	}
	gotLinked, err := bench.messages().GetThread(ctx, linked)
	if err != nil || gotLinked.State != domain.ThreadStateOpen {
		t.Errorf("linked thread = %+v, %v, want open", gotLinked, err)
	}
	if leftLinked := bench.id(`SELECT count(*) FROM crew_threads WHERE thread_id = $1 AND left_plan_at IS NOT NULL`, linked); leftLinked != 1 {
		t.Error("linked thread was not detached")
	}
}

func TestCancelWaitingRemovalAndFreezeReinforcementPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service := bench.service()
	crew := bench.install(ledPlan(true), nil)
	desk := bench.declare("bbbbb")
	bench.hold(crew, "desk", desk)

	if _, err := service.Remove(ctx, bench.owner(), crew, structuresapp.Decision{}); err != nil {
		t.Fatalf("schedule removal: %v", err)
	}
	obs := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	work, ok, err := obs.ReadCrewWork(ctx, crew, domain.AskedGesture{})
	if err != nil || !ok || !work.WaitingRemoval {
		t.Fatalf("ReadCrewWork = %+v, %v, %v, want WaitingRemoval=true", work, ok, err)
	}

	if _, err := service.CancelWaiting(ctx, bench.owner(), crew); err != nil {
		t.Fatalf("cancel waiting: %v", err)
	}
	bench.waits(crew, false)
	if marks := bench.id(`SELECT count(*) FROM structure_change_seats WHERE crew_id = $1`, crew); marks != 0 {
		t.Errorf("ready marks left = %d, want 0", marks)
	}
	work, ok, err = obs.ReadCrewWork(ctx, crew, domain.AskedGesture{})
	if err != nil || !ok || work.WaitingRemoval {
		t.Fatalf("after cancel ReadCrewWork WaitingRemoval = %v, want false", work.WaitingRemoval)
	}
	var refusal *domain.Refusal
	if _, err := service.CancelWaiting(ctx, bench.owner(), crew); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses {
		t.Errorf("cancel again = %v, want structure_refuses", err)
	}
}

func TestArchiveWithDissolveOnlyCrewAtomicPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service := bench.service()
	structure := bench.create(ledPlan(true), nil)
	installed, err := service.Install(ctx, bench.owner(), structuresapp.CrewSetup{
		StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves,
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	crew := installed.Crews[0].ID
	shown, err := service.ArchiveWithDissolve(ctx, bench.owner(), structure, "End of project", true)
	if err != nil || shown.Record.ArchivedAt == nil || len(shown.Crews) != 0 {
		t.Fatalf("archive with dissolve = %+v, %v", shown, err)
	}
	if _, err := bench.crews.GetCrew(ctx, bench.user, crew); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("dissolved crew still active: %v", err)
	}

	second := bench.create(ledPlan(true), nil)
	for _, name := range []string{"A", "B"} {
		if _, err := service.Install(ctx, bench.owner(), structuresapp.CrewSetup{
			StructureID: second, Version: 1, Name: name, Mode: domain.CrewObserves,
		}); err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
	}
	var refusal *domain.Refusal
	if _, err := service.ArchiveWithDissolve(ctx, bench.owner(), second, "Too many", true); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureFollowed {
		t.Errorf("archive 2 crews = %v, want structure_followed", err)
	}
}

func TestPausedCrewDissolutionResumesOnlyLinkedThreadWakeupsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service := bench.service()
	service.SetCrewPauses(bench.crews, time.UTC)

	structure := bench.create(ledPlan(true), nil)
	installed, err := service.Install(ctx, bench.owner(), structuresapp.CrewSetup{
		StructureID: structure, Version: 1, Name: "Paused", Mode: domain.CrewBlocks,
	})
	if err != nil || len(installed.Crews) != 1 {
		t.Fatalf("install: %+v, %v", installed.Crews, err)
	}
	crew := installed.Crews[0].ID
	standing := bench.standing(crew)
	linked := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Linked work', $1, 'personal', $2) RETURNING id`, bench.gemini, bench.user)
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, linked_at)
		SELECT $1, id, structure_id, version_number, 'thread', 'linked', $3 FROM crews WHERE id = $2`, linked, crew, bench.now)
	otherSession := bench.declare("eeeee")
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, linked, bench.claude, otherSession)

	overdue := time.Now().UTC().Add(-30 * time.Minute)
	planWakeup, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID: standing, Body: "Plan pulse", FirstFireAt: overdue, EndsAt: &overdue, NextFireAt: &overdue, SetAt: overdue.Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("create plan wakeup: %v", err)
	}
	pgExec(t, ctx, bench.pool, `INSERT INTO crew_wakeups (wakeup_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint)
		SELECT $1, crew_id, structure_id, version_number, 'thread', plan_key, 'wakeups' FROM crew_threads WHERE thread_id = $2`, planWakeup.ID, standing)

	createdNonPlan, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID: standing, Body: "Ad-hoc on standing", FirstFireAt: overdue, EndsAt: &overdue, NextFireAt: &overdue, SetAt: overdue.Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("create non-plan wakeup on standing: %v", err)
	}

	linkedWakeup, err := bench.messages().CreateWakeup(ctx, domain.Wakeup{
		ThreadID: linked, Body: "Surviving linked reminder", FirstFireAt: overdue, EndsAt: &overdue, NextFireAt: &overdue, SetAt: overdue.Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("create non-plan wakeup on linked: %v", err)
	}

	pausedAt := overdue.Add(-15 * time.Minute)
	if err := bench.crews.SetCrewManualPause(ctx, crew, &pausedAt, ""); err != nil {
		t.Fatalf("pause crew: %v", err)
	}

	if _, err := service.Remove(ctx, bench.owner(), crew, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("dissolve paused crew: %v", err)
	}

	standingWakeups, err := bench.messages().ListWakeups(ctx, standing, true)
	if err != nil {
		t.Fatalf("list standing wakeups: %v", err)
	}
	byID := map[int64]domain.Wakeup{}
	for _, wk := range standingWakeups {
		byID[wk.ID] = wk
	}
	if got := byID[planWakeup.ID]; got.State != string(domain.WakeupStateStopped) || got.EndReason != "crew_removed" {
		t.Errorf("plan wakeup = %+v, want stopped/crew_removed", got)
	}
	if got := byID[createdNonPlan.ID]; got.State != string(domain.WakeupStateStopped) || got.EndReason != "thread_closed" {
		t.Errorf("created non-plan wakeup = %+v, want stopped/thread_closed", got)
	}

	linkedWakeups, err := bench.messages().ListWakeups(ctx, linked, true)
	if err != nil || len(linkedWakeups) != 1 {
		t.Fatalf("list linked wakeups = %+v, %v", linkedWakeups, err)
	}
	if got := linkedWakeups[0]; got.ID != linkedWakeup.ID || got.State != string(domain.WakeupStateStopped) || got.EndReason != domain.WakeupEndReasonMissedDuringPause {
		t.Errorf("linked wakeup = %+v, want stopped/missed_during_pause", got)
	}
}
