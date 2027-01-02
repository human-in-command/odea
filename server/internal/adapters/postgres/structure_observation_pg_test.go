package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type observingBench struct {
	*structureBench
	repo    *postgres.StructureObservationRepo
	service *shared.GestureObserver
	log     *bytes.Buffer
}

func newObservingBench(t *testing.T) (context.Context, *observingBench) {
	t.Helper()
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	log := &bytes.Buffer{}
	repo := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	service := shared.NewGestureObserver(postgres.NewTxManager(bench.pool), repo, ports.NewFakeClock(bench.now), slog.New(slog.NewTextHandler(log, nil)))
	return ctx, &observingBench{structureBench: bench, repo: repo, service: service, log: log}
}

func (bench *observingBench) hold(crew, session int64, seat domain.SeatKey) {
	bench.t.Helper()
	if _, err := bench.crews.HoldSeat(bench.ctx, bench.user, crew, seat, session, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		bench.t.Fatalf("seat session %d in %s: %v", session, seat, err)
	}
}

func (bench *observingBench) thread(subject string, opener int64, present ...int64) int64 {
	bench.t.Helper()
	thread := bench.id(`INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
		VALUES ($1, $2, $3, $4, $4, 'personal', $5) RETURNING id`, subject, bench.claude, opener, bench.now, bench.user)
	for _, session := range present {
		pgExec(bench.t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
			thread, bench.claude, session, bench.now)
	}
	return thread
}

func (bench *observingBench) ask(kind domain.StructureGestureKind, thread, session int64) domain.AskedGesture {
	return domain.AskGesture(kind, thread, domain.Actor{Kind: domain.ActorSession, AgentID: bench.claude, SessionID: session, UserID: bench.user})
}

func (bench *observingBench) actor(session int64) domain.RecordedActor {
	return domain.RecordedActor{Agent: bench.claude, Session: session}
}

func (bench *observingBench) observed() []string {
	bench.t.Helper()
	rows, err := bench.pool.Query(bench.ctx, `
		SELECT concat_ws(' ', gesture, verdict, reason, author_party, author_seat_key, seat_constraint, thread_constraint) FROM structure_observations ORDER BY id`)
	if err != nil {
		bench.t.Fatalf("read the observations: %v", err)
	}
	defer rows.Close()
	lines := []string{}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			bench.t.Fatalf("scan an observation: %v", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		bench.t.Fatalf("read the observations: %v", err)
	}
	return lines
}

func (bench *observingBench) observe(ctx context.Context, asked domain.AskedGesture) {
	bench.t.Helper()
	if err := bench.service.ObserveGesture(ctx, asked); err != nil {
		bench.t.Errorf("a crew that observes stops a %s: %v", asked.Kind, err)
	}
}

func TestEveryGestureOfACrewIsObservedPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk, stranger := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ddddd")
	person := bench.id(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo) VALUES ($1, $2, 'alice', 'human', '') RETURNING id`, bench.machine, bench.user)
	thread := bench.thread("One task", lead, lead, desk)

	everyGesture := func() {
		for _, kind := range domain.AllStructureGestureKinds() {
			bench.observe(ctx, bench.ask(kind, thread, lead))
		}
	}
	everyGesture()
	if got := bench.observed(); len(got) != 0 || bench.log.Len() != 0 {
		t.Fatalf("without a structure, observed %q, log %q", got, bench.log)
	}

	crew := bench.team()
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	towards := func(asked domain.AskedGesture, targets ...domain.RecordedActor) domain.AskedGesture {
		asked.Targets = targets
		return asked
	}
	opening := bench.ask(domain.StructureGestureOpenThread, thread, stranger)
	opening.Named = []domain.RecordedActor{bench.actor(lead)}
	raising := towards(bench.ask(domain.StructureGestureChangeLevel, 0, desk), bench.actor(desk))
	raising.Run.Level = domain.CognitiveLevelMax
	launching := bench.ask(domain.StructureGestureLaunchSession, 0, lead)
	launching.Seat, launching.Run.Level = "desk", domain.CognitiveLevelStandard
	cases := []struct {
		asked domain.AskedGesture
		want  string
	}{
		{opening, "open_thread yes never_refused owner_agents"},
		{bench.ask(domain.StructureGestureOpenThread, thread, lead), "open_thread agreement not_foreseen seat lead opens_threads"},
		{towards(bench.ask(domain.StructureGestureEnterThread, thread, lead), bench.actor(stranger)), "enter_thread agreement not_foreseen seat lead participants"},
		{domain.AskGesture(domain.StructureGestureEnterThread, thread, domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}), "enter_thread yes never_refused owner"},
		{bench.ask(domain.StructureGestureLeaveThread, thread, desk), "leave_thread yes foreseen seat desk"},
		{launching, "launch_session yes foreseen seat lead"},
		{towards(bench.ask(domain.StructureGestureWake, thread, desk), domain.RecordedActor{Agent: person}), "question_owner yes foreseen seat desk"},
		{towards(bench.ask(domain.StructureGestureWake, thread, lead), bench.actor(desk)), "wake yes foreseen seat lead"},
		{towards(bench.ask(domain.StructureGestureAlertAbove, thread, desk), bench.actor(lead)), "alert_above yes never_refused seat desk"},
		{bench.ask(domain.StructureGestureRenameThread, thread, lead), "rename_thread agreement not_foreseen seat lead goal"},
		{bench.ask(domain.StructureGestureCloseThread, thread, lead), "close_thread yes foreseen seat lead"},
		{bench.ask(domain.StructureGestureReopenThread, thread, lead), "reopen_thread agreement not_foreseen seat lead opens_threads"},
		{raising, "change_level no limit_reached seat desk levels"},
	}
	want := []string{}
	for _, tc := range cases {
		bench.observe(ctx, tc.asked)
		want = append(want, tc.want)
	}
	if got := bench.observed(); !slices.Equal(got, want) || bench.log.Len() != 0 {
		t.Errorf("observed\n%s\nwant\n%s\nlog %s", strings.Join(got, "\n"), strings.Join(want, "\n"), bench.log)
	}

	pgExec(t, ctx, bench.pool, `UPDATE crews SET removed_at = $2 WHERE id = $1`, crew, bench.now)
	everyGesture()
	if got := bench.observed(); len(got) != len(want) {
		t.Errorf("a removed crew is still observed: %d rows, want %d", len(got), len(want))
	}
}

func TestTheWorkOfACrewIsReadAsItStandsPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, lead, desk := bench.team(), bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	failed, _ := bench.launchInto(lead, "desk")
	under, _ := bench.launchInto(lead, "")
	helper := bench.arrive(under, "ccccc")
	pgExec(t, ctx, bench.pool, `UPDATE actions SET requester_session_id = $2 WHERE id = $1`, under, lead)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, helper, under)
	first, second := bench.thread("One task", lead), bench.thread("Another task", lead)
	closed := bench.thread("Done", lead)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = $1`, closed, bench.now)

	work, isWorking, err := bench.repo.ReadCrewWork(ctx, crew, domain.AskedGesture{Kind: domain.StructureGestureOpenThread, Thread: second})
	if err != nil || !isWorking {
		t.Fatalf("read the work of the crew: %v, %v", isWorking, err)
	}
	if len(work.Situation.Plan.Seats) != 2 || work.Situation.Owner != bench.user || work.Version != 1 || len(work.Situation.Sessions) != 4 {
		t.Errorf("the crew at work = %+v", work)
	}
	isHelper := func(session domain.CrewSession) bool {
		return session.Under == "lead" && session.LaunchedBy != 0 && session.CanAnswer
	}
	isReserved := func(session domain.CrewSession) bool { return session.Seat == "desk" && !session.CanAnswer }
	if !slices.ContainsFunc(work.Situation.Sessions, isHelper) || !slices.ContainsFunc(work.Situation.Sessions, isReserved) {
		t.Errorf("the helper or the reserved seat is missing from %+v", work.Situation.Sessions)
	}
	if threads := work.Situation.Threads; len(threads) != 1 || threads[0].ID != first || threads[0].OpenedBy != "lead" {
		t.Errorf("the open threads = %+v, want thread %d of the lead", threads, first)
	}
	again, _, err := bench.repo.ReadCrewWork(ctx, crew, domain.AskedGesture{Kind: domain.StructureGestureLaunchSession, Repeats: failed})
	if err != nil || again.RepeatedSeat != "desk" || len(again.Situation.Sessions) != 3 {
		t.Errorf("a second attempt reads %+v, %v: want the seat of the first, not counted twice", again, err)
	}
}

func TestAThreadWithoutACreatorIsReadPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, lead := bench.team(), bench.declare("aaaaa")
	bench.hold(crew, lead, "lead")
	thread := bench.thread("One task", lead, lead)
	pgExec(t, ctx, bench.pool, `ALTER TABLE threads ALTER COLUMN created_by DROP NOT NULL`)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET created_by = NULL, created_session = NULL WHERE id = $1`, thread)
	around, err := bench.repo.ReadGestureSurroundings(ctx, bench.ask(domain.StructureGestureCloseThread, thread, lead))
	if err != nil || len(around.Present) != 1 || around.Opener.Session != 0 || around.Opener.Hold.CrewID != 0 {
		t.Errorf("a thread Odea opened reads %+v, %v", around, err)
	}
}

func TestALineageThatGoesAwayLeavesItsObservationsPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, lead := bench.team(), bench.declare("aaaaa")
	bench.hold(crew, lead, "lead")
	bench.observe(ctx, bench.ask(domain.StructureGestureCloseThread, bench.thread("One task", lead, lead), lead))
	gone := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, bench.declare("bbbbb"))
	pgExec(t, ctx, bench.pool, `UPDATE structure_observations SET author_lineage_id = $1`, gone)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET lineage_id = NULL WHERE lineage_id = $1`, gone)
	pgExec(t, ctx, bench.pool, `DELETE FROM session_lineages WHERE id = $1`, gone)
	if kept := bench.id(`SELECT count(*) FROM structure_observations WHERE author_lineage_id IS NULL AND author_seat_key = 'lead'`); kept != 1 {
		t.Errorf("%d observations kept without their lineage, want 1", kept)
	}
}

func TestAnObservationThatFailsLeavesTheGestureWholePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, lead := bench.team(), bench.declare("aaaaa")
	bench.hold(crew, lead, "lead")
	thread := bench.thread("One task", lead, lead)
	err := postgres.NewTxManager(bench.pool).WithinTx(ctx, func(txCtx context.Context) error {
		bench.observe(txCtx, bench.ask("a gesture the table refuses", thread, lead))
		tag, err := postgres.QuerierFromContext(txCtx, bench.pool).Exec(txCtx, `UPDATE threads SET subject = 'Renamed' WHERE id = $1`, thread)
		if err == nil && tag.RowsAffected() != 1 {
			err = errors.New("the thread is not renamed")
		}
		return err
	})
	if err != nil {
		t.Fatalf("the gesture fails with its observation: %v", err)
	}
	if renamed := bench.id(`SELECT count(*) FROM threads WHERE id = $1 AND subject = 'Renamed'`, thread); renamed != 1 {
		t.Error("the gesture is lost with its observation")
	}
	if got := bench.observed(); len(got) != 0 || !strings.Contains(bench.log.String(), "level=ERROR") {
		t.Errorf("observed %q, log %q: want no row and an error", got, bench.log)
	}
}

func TestObservationsFollowTheLineagePG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, lead, heir := bench.team(), bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, lead, "lead")
	bench.hold(crew, heir, "desk")
	bench.observe(ctx, bench.ask(domain.StructureGestureCloseThread, bench.thread("One task", heir, heir), heir))
	bench.handOver(lead, heir)
	shared := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, lead)
	if author := bench.id(`SELECT author_lineage_id FROM structure_observations`); author != shared {
		t.Errorf("the observation belongs to lineage %d, want %d", author, shared)
	}
}

func TestObservingStaysWithinItsBudgetPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	crew, lead, desk := bench.team(), bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	for _, history := range []string{
		`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
		 SELECT $1, 'h' || lpad(n::text, 4, '0'), 'claude-code', 'push', $2, $2, $2, 'expired' FROM generate_series(1, 2000) n`,
		`INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, state, closed_at, scope, owner_user_id)
		 SELECT 'Past task', $1, s.id, $2, $2, 'closed', $2, 'personal', m.owner_user_id
		 FROM sessions s JOIN agents a ON a.id = s.agent_id JOIN machines m ON m.id = a.machine_id WHERE s.agent_id = $1 AND s.code LIKE 'h%'`,
	} {
		pgExec(t, ctx, bench.pool, history, bench.claude, bench.now)
	}
	pgExec(t, ctx, bench.pool, `INSERT INTO session_lineages (current_session_id) SELECT id FROM sessions WHERE code LIKE 'h%'`)
	pgExec(t, ctx, bench.pool, `UPDATE sessions s SET lineage_id = l.id FROM session_lineages l WHERE l.current_session_id = s.id AND s.code LIKE 'h%'`)
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at, ended_at, end_reason)
		SELECT $1, 'desk', lineage_id, $2, $2, 'expired' FROM sessions WHERE code LIKE 'h%'`, crew, bench.now)
	pgExec(t, ctx, bench.pool, `ANALYZE`)
	thread := bench.thread("One task", lead, lead, desk)

	const rounds = 100
	var took []time.Duration
	for range rounds {
		for _, kind := range []domain.StructureGestureKind{domain.StructureGestureOpenThread, domain.StructureGestureCloseThread, domain.StructureGestureLaunchSession} {
			started := time.Now()
			bench.observe(ctx, bench.ask(kind, thread, lead))
			took = append(took, time.Since(started))
		}
	}
	slices.Sort(took)
	if slowest := took[len(took)*95/100]; slowest > 20*time.Millisecond || bench.log.Len() != 0 {
		t.Errorf("95 %% of the gestures take up to %v, want 20ms at most; log %s", slowest, bench.log)
	}
}

func TestBlockModeHoldsLoweredLimitsAndConcurrentLaunchesPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	plan := supportPlan("")
	plan.Seats[0].Above = "lead"
	plan.Seats[0].HeldBy = domain.PlanCount{AtMost: 2}
	underLead := 2
	lead := plan.Seats[0]
	lead.Key, lead.Name, lead.Above, lead.HeldBy, lead.SessionsUnder = "lead", "Lead", "", domain.PlanCount{AtMost: 1}, &underLead
	lead.OpensThreads = &domain.SeatThreadOpening{Total: &domain.PlanCount{AtMost: 2}}
	plan.Seats = append(plan.Seats, lead)
	structure := bench.create(plan, nil)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, Name: "Strict", Mode: domain.CrewBlocks, CreatedAt: bench.now})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	leadSess, first, second := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, leadSess, "lead")
	bench.hold(crew, first, "desk")
	bench.hold(crew, second, "desk")
	t1, t2 := bench.thread("One", leadSess, leadSess), bench.thread("Two", leadSess, leadSess)

	plan.Seats[0].HeldBy = domain.PlanCount{AtMost: 1}
	one := 1
	plan.Seats[1].SessionsUnder = &one
	plan.Seats[1].OpensThreads.Total = &domain.PlanCount{AtMost: 1}
	nextVersion, err := bench.structures.AddStructureVersion(ctx, bench.user, domain.StructureVersion{
		StructureID: structure, Name: "Support", Purpose: "Answers customers", Plan: plan, Reason: "Tighten limits", CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("add tightened version: %v", err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE crews SET version_number = $2 WHERE id = $1`, crew, nextVersion)
	bench.open(crew, leadSess, first, second)

	launchDesk := bench.ask(domain.StructureGestureLaunchSession, 0, leadSess)
	launchDesk.Seat, launchDesk.Run.Level = "desk", domain.CognitiveLevelStandard
	if err := bench.service.ObserveGesture(ctx, launchDesk); err == nil {
		t.Fatal("launch allowed while 2 of 1 hold desk")
	}
	if err := bench.service.ObserveGesture(ctx, bench.ask(domain.StructureGestureOpenThread, bench.thread("Three", leadSess), leadSess)); err == nil {
		t.Fatal("open thread allowed while 2 of 1 are open")
	}
	bench.close(first, apiv3.SessionEndStopRequested)
	if err := bench.service.ObserveGesture(ctx, launchDesk); err == nil {
		t.Fatal("launch allowed while still at 1 of 1")
	}
	bench.close(second, apiv3.SessionEndStopRequested)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = ANY($1::bigint[])`, []int64{t1, t2}, bench.now)

	actions := []int64{bench.launch(leadSess), bench.launch(leadSess)}
	launches := bench.launches()
	tx := postgres.NewTxManager(bench.pool)
	results := make([]error, 2)
	var wg sync.WaitGroup
	for index, actionID := range actions {
		wg.Go(func() {
			results[index] = tx.WithinTx(ctx, func(txCtx context.Context) error {
				if err := bench.service.ObserveGesture(txCtx, launchDesk); err != nil {
					return err
				}
				_, err := launches.ReserveLaunchedSeat(txCtx, domain.SeatLaunch{
					ActionID: actionID, LauncherSessionID: leadSess, Seat: "desk",
				}, bench.now)
				return err
			})
		})
	}
	wg.Wait()
	succeeded, refused := 0, 0
	for _, res := range results {
		var stopped *domain.StoppedGesture
		switch {
		case res == nil:
			succeeded++
		case errors.As(res, &stopped):
			refused++
		default:
			t.Errorf("unexpected concurrent launch error: %v", res)
		}
	}
	if succeeded != 1 || refused != 1 {
		t.Errorf("concurrent launches: %d succeeded, %d refused, want 1 and 1", succeeded, refused)
	}
	if counts, err := bench.count(bench.user, crew); err != nil || counts["desk"] != 1 {
		t.Errorf("desk holds after concurrent launches = %v, %v, want 1", counts, err)
	}
}
