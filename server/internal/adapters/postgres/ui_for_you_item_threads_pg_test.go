package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestListForYouItemThreadsSessionOriginIsTheSpawnAction(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed exec: %v\n%s", err, query)
		}
	}

	user := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('fyo-owner', 'FYO Owner', 'fyo-owner@example.test', FALSE, 'active', $1) RETURNING id`, now)
	mach := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'fyo-box', 'machine', $2) RETURNING id`, user, now)
	agent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'codex', 'fyo-dev', 'repo-fyo', $2, $2) RETURNING id`, mach, now)
	thread := func(subject string) int64 {
		return insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
			VALUES ($1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, subject, agent, now, user)
	}
	session := func(code string) int64 {
		return insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'codex', 'push', $3, $3) RETURNING id`, agent, code, now)
	}
	action := func(kind string, target int64, origin int64, at time.Time) int64 {
		return insert(`INSERT INTO actions (type, target_session_id, origin_thread_id, requester_kind, requester_handle, depth, state, requested_at)
			VALUES ($1, $2, $3, 'operator', 'fyo@odea', 1, 'done', $4) RETURNING id`, kind, target, origin, at)
	}

	threadSpawn := thread("Spawn thread origin")
	threadTerminate := thread("Terminate thread origin")
	threadLegacy := thread("Legacy spawn thread origin")
	threadEarlier := thread("Earlier legacy spawn origin")

	linked := session("fyo01")
	spawnLinked := action(domain.ActionTypeSessionSpawn, linked, threadSpawn, now)
	exec(`UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, linked, spawnLinked)
	action(domain.ActionTypeSessionTerminate, linked, threadTerminate, now.Add(time.Hour))

	terminateOnly := session("fyo02")
	action(domain.ActionTypeSessionTerminate, terminateOnly, threadTerminate, now)

	legacy := session("fyo03")
	action(domain.ActionTypeSessionSpawn, legacy, threadEarlier, now)
	action(domain.ActionTypeSessionSpawn, legacy, threadLegacy, now.Add(time.Minute))

	repo := postgres.NewUIRepo(pool)
	_, sessionThreads, subjects, err := repo.ListForYouItemThreads(ctx, user, nil, []int64{linked, terminateOnly, legacy})
	if err != nil {
		t.Fatalf("ListForYouItemThreads: %v", err)
	}
	if got := sessionThreads[linked]; got != threadSpawn {
		t.Fatalf("linked session origin = %d, want spawn thread %d", got, threadSpawn)
	}
	if got, ok := sessionThreads[terminateOnly]; ok {
		t.Fatalf("terminate-only session origin = %d, want none", got)
	}
	if got := sessionThreads[legacy]; got != threadEarlier {
		t.Fatalf("legacy session origin = %d, want earliest spawn thread %d", got, threadEarlier)
	}
	if subjects[threadSpawn] == "" || subjects[threadEarlier] == "" {
		t.Fatalf("readable origin threads missing from subjects: %+v", subjects)
	}
}
