package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
)

// TestOpenedWithoutCreatorPG checks on real PostgreSQL which threads the opening
// event flags as opened for others, their creator not entering them: only a
// thread whose 'opened' event carries outside=true answers true.
func TestOpenedWithoutCreatorPG(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}

	ownerID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('owdown', 'Opened Owner', 'owdown@example.test', FALSE, $1) RETURNING id`, now)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'owd-host', 'machine', $2) RETURNING id`, ownerID, now)
	agentID := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'opener', 'example/repo', $2, $2) RETURNING id`, machineID, now)

	newThread := func(subject string) int64 {
		return insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
			VALUES ($1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, subject, agentID, now, ownerID)
	}
	// message seeds a system line of the thread: its kind, event and event data.
	message := func(threadID int64, kind string, event *string, data *string) {
		t.Helper()
		// A system line has no author agent, its creator is the caused-by agent; any other
		// line has its author (the CHECK constraints of messages require exactly that).
		if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, caused_by_agent, content, event, event_data, created_at)
			VALUES ($1, $2, $3,
				CASE WHEN $3 = 'system' THEN NULL ELSE $4::BIGINT END,
				CASE WHEN $3 = 'system' THEN $4::BIGINT ELSE NULL END,
				'line', $5, $6::jsonb, $7)`,
			threadID, ownerID, kind, agentID, event, data, now); err != nil {
			t.Fatalf("seed message: %v", err)
		}
	}
	str := func(s string) *string { return &s }

	outside := newThread("opened for others")
	message(outside, "system", str("opened"), str(`{"actor":{"kind":"agent","name":"opener@owd-host"},"outside":true}`))

	entered := newThread("opened with its creator")
	message(entered, "system", str("opened"), str(`{"actor":{"kind":"agent","name":"opener@owd-host"}}`))

	wrongEvent := newThread("outside flag on another event")
	message(wrongEvent, "system", str("goal"), str(`{"outside":true}`))

	plainMessage := newThread("outside flag on a message")
	message(plainMessage, "message", nil, str(`{"outside":true}`))

	empty := newThread("no opening event")

	repo := postgres.NewMessagingRepo(pool)
	cases := []struct {
		name     string
		threadID int64
		want     bool
	}{
		{"opened for others", outside, true},
		{"opened with its creator", entered, false},
		{"outside flag on another event kind", wrongEvent, false},
		{"outside flag on a plain message", plainMessage, false},
		{"no opening event", empty, false},
	}
	for _, tc := range cases {
		got, err := repo.OpenedWithoutCreator(ctx, tc.threadID)
		if err != nil {
			t.Fatalf("%s: OpenedWithoutCreator: %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%s: OpenedWithoutCreator = %v, want %v", tc.name, got, tc.want)
		}
	}
}
