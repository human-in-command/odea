package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/shared/apiv3"
)

type terminationSeed struct {
	userID, machineID, agentID    int64
	targetID, firstID, secondID   int64
	owner, first, second, foreign domain.Actor
}

func seedTermination(t *testing.T, ctx context.Context, pool *pgxpool.Pool, now time.Time) terminationSeed {
	t.Helper()
	var s terminationSeed
	s.userID = pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('term_owner', 'Alice', 'term@example.test', 'active', $1) RETURNING id
	`, now)
	s.machineID = pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'termbox', 'machine', $2) RETURNING id
	`, s.userID, now)
	s.agentID = pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'term-agent', 'codex', 'perso/odea') RETURNING id
	`, s.machineID)
	session := func(code string) int64 {
		return pgSeedOne(t, ctx, pool, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'codex', 'push', $3, $3) RETURNING id
		`, s.agentID, code, now)
	}
	s.targetID, s.firstID, s.secondID = session("trm01"), session("trm02"), session("trm03")
	actor := func(sessionID int64) domain.Actor {
		return domain.Actor{Kind: domain.ActorSession, UserID: s.userID, MachineID: s.machineID, AgentID: s.agentID, SessionID: sessionID}
	}
	s.owner = domain.Actor{Kind: domain.ActorOperator, UserID: s.userID}
	s.first, s.second = actor(s.firstID), actor(s.secondID)
	s.foreign = domain.Actor{Kind: domain.ActorOperator, UserID: s.userID + 1000}
	return s
}

func newTerminationFixture(t *testing.T) (context.Context, *pgxpool.Pool, *orchestrationapp.Service, *ports.FakeClock, terminationSeed) {
	t.Helper()
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := ports.NewFakeClock(time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	txMgr := postgres.NewTxManager(pool)
	bus := &creditPauseEventBus{}
	msgSvc := testmessaging.New(txMgr, postgres.NewMessagingRepo(pool), postgres.NewAuthRepo(pool), bus, clk)
	svc := testorchestration.New(txMgr, postgres.NewOrchestrationRepo(pool).WithClock(clk), postgres.NewMachineRepo(pool), postgres.NewSessionRepo(pool), msgSvc, bus, clk)
	return ctx, pool, svc, clk, seedTermination(t, ctx, pool, clk.Now())
}

func terminationState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id int64) string {
	t.Helper()
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM session_termination_requests WHERE id = $1`, id).Scan(&state); err != nil {
		t.Fatalf("read request %d: %v", id, err)
	}
	return state
}

func TestTerminationRequestsAtOnceCreateOnePG(t *testing.T) {
	ctx, pool, svc, _, seed := newTerminationFixture(t)
	actors := []domain.Actor{seed.first, seed.second, seed.first, seed.second}
	ids := make([]int64, len(actors))
	created := make([]bool, len(actors))
	errs := make([]error, len(actors))
	var wg sync.WaitGroup
	for i, actor := range actors {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, isNew, err := svc.RequestSessionTermination(ctx, actor, seed.targetID, "stuck")
			ids[i], created[i], errs[i] = req.ID, isNew, err
		}()
	}
	wg.Wait()
	news := 0
	for i := range actors {
		if errs[i] != nil {
			t.Fatalf("request %d: %v", i, errs[i])
		}
		if ids[i] != ids[0] {
			t.Fatalf("requests point to %v, want one", ids)
		}
		if created[i] {
			news++
		}
	}
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM session_termination_requests`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if news != 1 || rows != 1 {
		t.Fatalf("created = %d, rows = %d, want 1 and 1", news, rows)
	}
}

func TestTerminationRequestWithdrawnWhenSessionEndsPG(t *testing.T) {
	ctx, pool, svc, clk, seed := newTerminationFixture(t)
	req, _, err := svc.RequestSessionTermination(ctx, seed.first, seed.targetID, "stuck")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := postgres.NewSessionRepo(pool).CloseSession(ctx, seed.targetID, apiv3.SessionEndStopRequested, clk.Now()); err != nil {
		t.Fatal(err)
	}
	if got := terminationState(t, ctx, pool, req.ID); got != "withdrawn" {
		t.Fatalf("state = %s, want withdrawn", got)
	}
	_, _, err = svc.ApproveSessionTermination(ctx, seed.owner, req.ID)
	assertTerminationRefusal(t, err, apiv3.CodeAlreadyResolved)
	_, _, err = svc.RequestSessionTermination(ctx, seed.first, seed.targetID, "still")
	assertTerminationRefusal(t, err, apiv3.CodeSessionEnded)
}

func TestTerminationRequestAnswersPG(t *testing.T) {
	ctx, pool, svc, _, seed := newTerminationFixture(t)
	req, _, err := svc.RequestSessionTermination(ctx, seed.first, seed.targetID, "stuck")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.RefuseSessionTermination(ctx, seed.second, req.ID)
	assertTerminationRefusal(t, err, apiv3.CodeUIOnly)
	_, err = svc.RefuseSessionTermination(ctx, seed.foreign, req.ID)
	assertTerminationRefusal(t, err, apiv3.CodeNotFound)

	if _, err := svc.RefuseSessionTermination(ctx, seed.owner, req.ID); err != nil {
		t.Fatal(err)
	}
	var notices int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM breadcrumbs WHERE to_session = $1 AND thread_id IS NULL`, seed.firstID).Scan(&notices); err != nil {
		t.Fatal(err)
	}
	if notices != 1 {
		t.Fatalf("notices to the requester = %d, want 1", notices)
	}

	again, isNew, err := svc.RequestSessionTermination(ctx, seed.first, seed.targetID, "really stuck")
	if err != nil || !isNew {
		t.Fatalf("a new request after a refusal: new=%v err=%v", isNew, err)
	}
	approved, action, err := svc.ApproveSessionTermination(ctx, seed.owner, again.ID)
	if err != nil {
		t.Fatal(err)
	}
	if approved.State != domain.SessionTerminationRequestApproved || action.ID <= 0 || action.Type != domain.ActionTypeSessionTerminate {
		t.Fatalf("approval = %+v, action = %+v", approved, action)
	}
	if got := terminationState(t, ctx, pool, again.ID); got != "approved" {
		t.Fatalf("state = %s, want approved", got)
	}
}

func assertTerminationRefusal(t *testing.T, err error, want apiv3.RefusalCode) {
	t.Helper()
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != want {
		t.Fatalf("error = %v, want refusal %s", err, want)
	}
}

func TestSessionTerminationRequestsMigration000135(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000135_")); err != nil {
		t.Fatalf("migrate pre-000135: %v", err)
	}
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	seed := seedTermination(t, ctx, pool, now)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000135: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000135_session_termination_requests.sql")
	if err != nil {
		t.Fatalf("read 000135: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000135: %v", err)
	}
	id := pgSeedOne(t, ctx, pool, `
		INSERT INTO session_termination_requests (owner_user_id, target_session_id, requester_session_id, reason)
		VALUES ($1, $2, $3, 'stuck') RETURNING id
	`, seed.userID, seed.targetID, seed.firstID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO session_termination_requests (owner_user_id, target_session_id, requester_session_id, reason)
		VALUES ($1, $2, $3, 'twice')
	`, seed.userID, seed.targetID, seed.secondID); err == nil {
		t.Fatal("a second pending request must be refused by the index")
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'expired' WHERE id = $1`, seed.targetID, now); err != nil {
		t.Fatal(err)
	}
	if got := terminationState(t, ctx, pool, id); got != "withdrawn" {
		t.Fatalf("state = %s, want withdrawn", got)
	}
}
