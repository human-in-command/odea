package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func ovwSeedUser(t *testing.T, pool *pgxpool.Pool, login string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO users (login, display_name, email)
		VALUES ($1, $1, $1 || '@example.test')
		RETURNING id
	`, login).Scan(&id); err != nil {
		t.Fatalf("seed user %s: %v", login, err)
	}
	return id
}

func ovwSeedSession(t *testing.T, pool *pgxpool.Pool, owner int64, code string) int64 {
	t.Helper()
	ctx := context.Background()
	var machineID, agentID, sessionID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind)
		VALUES ($1, $2, 'machine')
		RETURNING id
	`, owner, "box-"+code).Scan(&machineID); err != nil {
		t.Fatalf("seed machine %s: %v", code, err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, $2, 'claude-code', 'perso/agora')
		RETURNING id
	`, machineID, "worker-"+code).Scan(&agentID); err != nil {
		t.Fatalf("seed agent %s: %v", code, err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, reasoning)
		VALUES ($1, $2, 'claude-code', 'push', 'claude-opus-4-6', 'high')
		RETURNING id
	`, agentID, code).Scan(&sessionID); err != nil {
		t.Fatalf("seed session %s: %v", code, err)
	}
	return sessionID
}

// ovwSpawn records that child was launched by parent, through a spawn action.
func ovwSpawn(t *testing.T, pool *pgxpool.Pool, child, parent int64) {
	t.Helper()
	ctx := context.Background()
	var actionID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO actions (type, target_session_id, requester_kind, requester_session_id, requester_handle,
			depth, state, parameters, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'agent', $2, 'ovw-parent', 1, 'done', '{}'::jsonb, now())
		RETURNING id
	`, child, parent).Scan(&actionID); err != nil {
		t.Fatalf("seed spawn action: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, child, actionID); err != nil {
		t.Fatalf("link spawn action: %v", err)
	}
}

// ovwRelaunch records that successor was relaunched from predecessor.
func ovwRelaunch(t *testing.T, pool *pgxpool.Pool, successor, predecessor int64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE sessions SET relaunch_of = $2 WHERE id = $1`, successor, predecessor); err != nil {
		t.Fatalf("link relaunch: %v", err)
	}
}

func ovwActivity(t *testing.T, pool *pgxpool.Pool, session int64, minute time.Time, seconds int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO activity_minutes (
			session_id, minute, working_seconds,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, requests
		)
		VALUES ($1, $2, $3, 0, 0, 0, 0, 0)
	`, session, minute, seconds); err != nil {
		t.Fatalf("seed activity: %v", err)
	}
}

// TestOverviewSessionWorkBucketsKeepEachSessionsOwner proves the store read groups
// work by the owner of the session machine, so the chain rule can tell owners apart.
func TestOverviewSessionWorkBucketsKeepEachSessionsOwner(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ownerA := ovwSeedUser(t, pool, "ovw-owner-a")
	ownerB := ovwSeedUser(t, pool, "ovw-owner-b")
	head := ovwSeedSession(t, pool, ownerA, "ovw-head")
	predA := ovwSeedSession(t, pool, ownerA, "ovw-pred-a")
	predB := ovwSeedSession(t, pool, ownerB, "ovw-pred-b")

	windowStart := domain.OverviewWorkWindowStart(time.Now().UTC(), 4)
	ovwActivity(t, pool, head, windowStart.Add(5*time.Minute), 10)
	ovwActivity(t, pool, predA, windowStart.Add(5*time.Minute), 5)
	ovwActivity(t, pool, predB, windowStart.Add(35*time.Minute), 7)

	rows, err := postgres.NewUIRepo(pool).ListOverviewSessionWorkBuckets(context.Background(),
		[]int64{head, predA, predB}, windowStart, 4)
	if err != nil {
		t.Fatalf("ListOverviewSessionWorkBuckets: %v", err)
	}
	got := make(map[int64]struct {
		owner           int64
		bucket, seconds int
	})
	for _, r := range rows {
		got[r.SessionID] = struct {
			owner           int64
			bucket, seconds int
		}{r.OwnerUserID, r.Bucket, r.WorkingSeconds}
	}
	want := map[int64]struct {
		owner           int64
		bucket, seconds int
	}{
		head:  {ownerA, 0, 10},
		predA: {ownerA, 0, 5},
		predB: {ownerB, 1, 7},
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want one per session %v", got, want)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("session %d: got %+v, want %+v", id, got[id], w)
		}
	}
}

// TestOverviewLauncherNodesClimbSpawnAndRelaunchButNotSuccessors proves the launcher
// graph follows spawn parents and relaunch predecessors upward, and never includes a
// successor that was created but is not part of any chain walked from the seeds.
func TestOverviewLauncherNodesClimbSpawnAndRelaunchButNotSuccessors(t *testing.T) {
	pool := testpg.NewDatabase(t)
	owner := ovwSeedUser(t, pool, "ovw-launch-owner")
	chef := ovwSeedSession(t, pool, owner, "ovw-chef")
	mid := ovwSeedSession(t, pool, owner, "ovw-mid")
	dev := ovwSeedSession(t, pool, owner, "ovw-dev")
	old := ovwSeedSession(t, pool, owner, "ovw-old")
	newer := ovwSeedSession(t, pool, owner, "ovw-new")
	failedSuccessor := ovwSeedSession(t, pool, owner, "ovw-failed")

	ovwSpawn(t, pool, mid, chef)
	ovwSpawn(t, pool, dev, mid)
	ovwSpawn(t, pool, old, chef)
	ovwRelaunch(t, pool, newer, old)
	ovwRelaunch(t, pool, failedSuccessor, mid)

	nodes, err := postgres.NewUIRepo(pool).ListOverviewLauncherNodes(context.Background(), []int64{dev, newer})
	if err != nil {
		t.Fatalf("ListOverviewLauncherNodes: %v", err)
	}
	byID := make(map[int64]struct{ relaunch, spawn int64 })
	for _, n := range nodes {
		var r, s int64
		if n.RelaunchOf != nil {
			r = *n.RelaunchOf
		}
		if n.SpawnParentID != nil {
			s = *n.SpawnParentID
		}
		byID[n.SessionID] = struct{ relaunch, spawn int64 }{r, s}
	}
	for id, want := range map[int64]struct{ relaunch, spawn int64 }{
		dev:   {0, mid},
		mid:   {0, chef},
		chef:  {0, 0},
		newer: {old, 0},
		old:   {0, chef},
	} {
		if got, ok := byID[id]; !ok || got != want {
			t.Errorf("node %d: got %+v (present %v), want %+v", id, got, ok, want)
		}
	}
	if _, ok := byID[failedSuccessor]; ok {
		t.Errorf("a successor outside the walked chains must not be in the graph")
	}
}
