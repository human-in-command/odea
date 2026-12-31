package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func forYouEndSession(t *testing.T, ctx context.Context, pool *pgxpool.Pool, seed terminationSeed, code string, now time.Time) int64 {
	t.Helper()
	return pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, $2, 'codex', 'push', $3, $3) RETURNING id
	`, seed.agentID, code, now)
}

func forYouEndRow(rows []uiports.UIForYouSessionEndRow, requestID int64) (uiports.UIForYouSessionEndRow, bool) {
	for _, row := range rows {
		if row.RequestID == requestID {
			return row, true
		}
	}
	return uiports.UIForYouSessionEndRow{}, false
}

func TestForYouSessionEndsPG(t *testing.T) {
	ctx, pool, svc, clk, seed := newTerminationFixture(t)
	repo := postgres.NewUIRepo(pool)
	now := clk.Now()

	pendingSession := forYouEndSession(t, ctx, pool, seed, "fye01", now)
	pendingReq, _, err := svc.RequestSessionTermination(ctx, seed.first, pendingSession, "Please end it")
	if err != nil {
		t.Fatalf("request pending: %v", err)
	}

	rows, _, _, err := repo.ListForYouOwnerCards(ctx, seed.userID, now)
	if err != nil {
		t.Fatalf("list session ends: %v", err)
	}
	row, ok := forYouEndRow(rows, pendingReq.ID)
	if !ok {
		t.Fatalf("pending request %d not listed in %+v", pendingReq.ID, rows)
	}
	if row.RequestState != "pending" || row.Reason != "Please end it" || row.ConnectorStep != "" {
		t.Fatalf("pending row = %+v", row)
	}
	if row.RequesterHandle != "term-agent@termbox" || row.Machine != "termbox" || row.SessionID != pendingSession {
		t.Fatalf("pending row identity = %+v", row)
	}

	approvedSession := forYouEndSession(t, ctx, pool, seed, "fye02", now)
	approvedReq, _, err := svc.RequestSessionTermination(ctx, seed.first, approvedSession, "Stuck")
	if err != nil {
		t.Fatalf("request approved: %v", err)
	}
	if _, _, err := svc.ApproveSessionTermination(ctx, seed.owner, approvedReq.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	rows, _, _, err = repo.ListForYouOwnerCards(ctx, seed.userID, now)
	if err != nil {
		t.Fatalf("list after approve: %v", err)
	}
	row, ok = forYouEndRow(rows, approvedReq.ID)
	if !ok || row.RequestState != "approved" || row.ConnectorStep != string(domain.SessionEndStepRequested) {
		t.Fatalf("approved row = %+v, listed %v", row, ok)
	}
	if _, err := pool.Exec(ctx, `UPDATE actions SET state = 'failed' WHERE target_session_id = $1`, approvedSession); err != nil {
		t.Fatalf("fail action: %v", err)
	}
	rows, _, _, err = repo.ListForYouOwnerCards(ctx, seed.userID, now)
	if err != nil {
		t.Fatalf("list after failure: %v", err)
	}
	row, ok = forYouEndRow(rows, approvedReq.ID)
	if !ok || row.ConnectorStep != string(domain.SessionEndStepFailed) {
		t.Fatalf("failed row = %+v, listed %v", row, ok)
	}

	staleSession := forYouEndSession(t, ctx, pool, seed, "fye03", now)
	staleReq, _, err := svc.RequestSessionTermination(ctx, seed.first, staleSession, "Old failure")
	if err != nil {
		t.Fatalf("request stale: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, 'operator', 'Odea', 1, 'failed', '{}'::jsonb, $3)
	`, domain.ActionTypeSessionTerminate, staleSession, now.Add(-2*time.Hour)); err != nil {
		t.Fatalf("insert old action: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE session_termination_requests SET state = 'approved', closed_at = $2, answered_by = $3 WHERE id = $1
	`, staleReq.ID, now, seed.userID); err != nil {
		t.Fatalf("approve by hand: %v", err)
	}
	rows, _, _, err = repo.ListForYouOwnerCards(ctx, seed.userID, now)
	if err != nil {
		t.Fatalf("list stale: %v", err)
	}
	row, ok = forYouEndRow(rows, staleReq.ID)
	if !ok || row.ConnectorStep != "" {
		t.Fatalf("stale action must be ignored: row = %+v, listed %v", row, ok)
	}

	endedSession := forYouEndSession(t, ctx, pool, seed, "fye04", now)
	endedReq, _, err := svc.RequestSessionTermination(ctx, seed.first, endedSession, "Will end elsewhere")
	if err != nil {
		t.Fatalf("request ended: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'detached' WHERE id = $1`, endedSession, now); err != nil {
		t.Fatalf("end session: %v", err)
	}

	refusedSession := forYouEndSession(t, ctx, pool, seed, "fye05", now)
	refusedReq, _, err := svc.RequestSessionTermination(ctx, seed.first, refusedSession, "Refused")
	if err != nil {
		t.Fatalf("request refused: %v", err)
	}
	if _, err := svc.RefuseSessionTermination(ctx, seed.owner, refusedReq.ID); err != nil {
		t.Fatalf("refuse: %v", err)
	}

	rows, _, _, err = repo.ListForYouOwnerCards(ctx, seed.userID, now)
	if err != nil {
		t.Fatalf("list final: %v", err)
	}
	for _, hidden := range []int64{endedReq.ID, refusedReq.ID} {
		if _, ok := forYouEndRow(rows, hidden); ok {
			t.Fatalf("request %d must not be listed: %+v", hidden, rows)
		}
	}
	if _, ok := forYouEndRow(rows, pendingReq.ID); !ok {
		t.Fatalf("pending request %d disappeared: %+v", pendingReq.ID, rows)
	}

	others, _, _, err := repo.ListForYouOwnerCards(ctx, seed.userID+1000, now)
	if err != nil {
		t.Fatalf("list other owner: %v", err)
	}
	if len(others) != 0 {
		t.Fatalf("another owner sees %d session ends", len(others))
	}
}
