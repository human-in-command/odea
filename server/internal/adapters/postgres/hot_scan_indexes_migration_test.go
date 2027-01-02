package postgres_test

import (
	"context"
	"io/fs"
	"reflect"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestHotScanIndexesMigration000095(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000095_")); err != nil {
		t.Fatalf("migrate pre-000095: %v", err)
	}
	seed := func(query string, args ...any) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'reader', 'demo') RETURNING id`, machineID)
	authorID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	session := func(code string) int64 {
		return seed(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, $2, 'claude-code', 'push') RETURNING id`, agentID, code)
	}
	reader, child, other := session("aaaaa"), session("bbbbb"), session("ccccc")

	thread := func(subject string) int64 {
		return seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ($1, $2, $3, 'personal') RETURNING id`, subject, userID, authorID)
	}
	message := func(threadID int64) int64 {
		return seed(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'message', $3, 'hello') RETURNING id`, threadID, userID, authorID)
	}
	first, second := thread("First"), thread("Second")
	seed(`INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member') RETURNING id`, first, agentID)
	seed(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member') RETURNING id`, first, agentID, reader)
	read := message(second)
	seed(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, reads_from) VALUES ($1, $2, $3, 'member', $4) RETURNING id`, second, agentID, reader, read+1)
	want := []int64{message(first), message(second), message(first)}

	spawn := func(requester, target, result any) {
		seed(`INSERT INTO actions (type, requester_kind, requester_session_id, requester_handle, target_session_id, target_installation_id, depth, state, result)
			VALUES ($1, 'agent', $2, 'h', $3, $4, 1, 'done', $5::jsonb) RETURNING id`,
			domain.ActionTypeSessionSpawn, requester, target, seed(`SELECT id FROM installations LIMIT 1`), result)
	}
	seed(`INSERT INTO installations (machine_id, tool) VALUES ($1, 'claude-code') RETURNING id`, machineID)
	spawn(reader, nil, nil)
	spawn(nil, child, nil)
	spawn(nil, nil, map[string]any{"session_id": other})
	spawn(nil, nil, map[string]any{"session_id": "not a number"})

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000095: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000095_hot_scan_indexes.sql")
	if err != nil {
		t.Fatalf("read 000095: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000095: %v", err)
	}

	activity, err := postgres.NewMessagingRepo(pool).LoadThreadActivity(ctx, 0, nil)
	edges := activity.Edges
	if err != nil {
		t.Fatalf("spawn edges: %v", err)
	}
	if len(edges) != 3 {
		t.Fatalf("spawn edges = %d, want one by requester, one by target and one by result", len(edges))
	}

	delivered := func(limit int) (ids []int64) {
		t.Helper()
		items, err := postgres.NewOrchestrationRepo(pool).FetchUndeliveredItems(ctx,
			domain.DeliverySessionState{SessionID: reader, AgentID: agentID}, 0, 0, limit)
		if err != nil {
			t.Fatalf("undelivered items: %v", err)
		}
		for _, it := range items {
			ids = append(ids, it.MessageID)
		}
		return ids
	}
	if got := delivered(50); !reflect.DeepEqual(got, want) {
		t.Fatalf("delivered %v, want %v: each message once, in order, none before reads_from", got, want)
	}
	if got := delivered(2); !reflect.DeepEqual(got, want[:2]) {
		t.Fatalf("delivered %v with limit 2, want %v: the oldest across threads", got, want[:2])
	}
}
