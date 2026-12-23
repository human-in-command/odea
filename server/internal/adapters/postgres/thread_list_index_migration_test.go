package postgres_test

import (
	"cmp"
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	messagingports "odea/server/internal/ports/messaging"
	uiports "odea/server/internal/ports/ui"
)

// TestThreadListIndexMigration000085 adds the index to a populated database, then
// checks that both reads of the thread list return what they returned before and
// read messages from the index alone.
func TestThreadListIndexMigration000085(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000085_")); err != nil {
		t.Fatalf("migrate pre-000085: %v", err)
	}
	threadIDs := seedThreadListMessages(ctx, t, pool)
	projectsBefore, countsBefore := readThreadList(ctx, t, pool, threadIDs)
	if len(projectsBefore) == 0 || len(countsBefore) == 0 {
		t.Fatalf("the fixture must yield rows: %d projects, %d counts", len(projectsBefore), len(countsBefore))
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000085: %v", err)
	}
	// Idempotent rerun: forget the applied version so the migrator runs it again.
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000085_thread_list_index.sql'`); err != nil {
		t.Fatalf("forget migration 000085: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("rerun 000085: %v", err)
	}

	projectsAfter, countsAfter := readThreadList(ctx, t, pool, threadIDs)
	if !reflect.DeepEqual(projectsBefore, projectsAfter) {
		t.Fatalf("session projects changed:\nbefore %+v\nafter  %+v", projectsBefore, projectsAfter)
	}
	if !reflect.DeepEqual(countsBefore, countsAfter) {
		t.Fatalf("message counts changed:\nbefore %+v\nafter  %+v", countsBefore, countsAfter)
	}

	// An index-only scan needs the visibility map that VACUUM writes.
	if _, err := pool.Exec(ctx, `VACUUM (ANALYZE) messages`); err != nil {
		t.Fatalf("vacuum: %v", err)
	}
	for name, query := range map[string]string{
		"session projects": postgres.ThreadSessionProjectRowsSQL,
		"message counts":   postgres.ThreadMessageCountsSQL,
	} {
		plan := explainWithoutHeapScans(ctx, t, pool, query, threadIDs)
		if !strings.Contains(plan, "Index Only Scan using ix_messages_thread_authors") {
			t.Fatalf("%s must read messages from the index alone:\n%s", name, plan)
		}
	}
}

// seedThreadListMessages fills several threads with plain, deleted, archived and
// system messages, with and without an author session, and returns some of the threads.
func seedThreadListMessages(ctx context.Context, t *testing.T, pool *pgxpool.Pool) []int64 {
	t.Helper()
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}
	userID := insert(`INSERT INTO users (login, display_name, email, platform_admin) VALUES ('operator', 'Operator', 'operator@example.test', TRUE) RETURNING id`)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := insert(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'worker', 'agent', 'repo') RETURNING id`, machineID)
	var sessionIDs []int64
	for _, code := range []string{"aaaaa", "bbbbb"} {
		sessionIDs = append(sessionIDs, insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, cwd) VALUES ($1, $2, 'adapter', 'poll', '/work/repo') RETURNING id`, agentID, code))
	}
	var threadIDs []int64
	for range 10 {
		threadID := insert(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Listed', $1, $2, 'personal') RETURNING id`, userID, agentID)
		threadIDs = append(threadIDs, threadID)
		// Enough text per row for the table to cost more to read than the index.
		if _, err := pool.Exec(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content,
			                      deleted_at, deleted_reason, archived_at)
			SELECT $1::bigint, $2::bigint,
			       CASE WHEN n % 7 = 0 THEN 'system' ELSE 'message' END,
			       CASE WHEN n % 7 = 0 THEN NULL ELSE $3::bigint END,
			       CASE WHEN n % 5 = 0 THEN NULL WHEN n % 2 = 0 THEN $4::bigint ELSE $5::bigint END,
			       repeat('word ', 100),
			       CASE WHEN n % 11 = 0 THEN now() END,
			       CASE WHEN n % 11 = 0 THEN 'removed' END,
			       CASE WHEN n % 13 = 0 THEN now() END
			FROM generate_series(1, 300) AS n
		`, threadID, userID, agentID, sessionIDs[0], sessionIDs[1]); err != nil {
			t.Fatalf("seed messages: %v", err)
		}
	}
	return threadIDs[:3]
}

// readThreadList runs both reads through their repositories, in a stable order.
func readThreadList(ctx context.Context, t *testing.T, pool *pgxpool.Pool, threadIDs []int64) ([]uiports.ThreadSessionProjectRow, []messagingports.ThreadMessageCountRow) {
	t.Helper()
	projects, err := postgres.NewUIRepo(pool).ListThreadSessionProjectRows(ctx, threadIDs)
	if err != nil {
		t.Fatalf("list session projects: %v", err)
	}
	// Both sessions share their project fields, so the thread is enough to order rows.
	slices.SortFunc(projects, func(a, b uiports.ThreadSessionProjectRow) int {
		return cmp.Compare(a.ThreadID, b.ThreadID)
	})
	counts, err := postgres.NewMessagingRepo(pool).ListThreadMessageCounts(ctx, threadIDs)
	if err != nil {
		t.Fatalf("list message counts: %v", err)
	}
	slices.SortFunc(counts, func(a, b messagingports.ThreadMessageCountRow) int {
		return cmp.Or(cmp.Compare(a.ThreadID, b.ThreadID), cmp.Compare(a.AuthorAgentID, b.AuthorAgentID))
	})
	return projects, counts
}

// explainWithoutHeapScans returns the plan of query with sequential and bitmap scans off.
func explainWithoutHeapScans(ctx context.Context, t *testing.T, pool *pgxpool.Pool, query string, threadIDs []int64) string {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off; SET LOCAL enable_bitmapscan = off`); err != nil {
		t.Fatalf("set: %v", err)
	}
	rows, err := tx.Query(ctx, `EXPLAIN `+query, threadIDs)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read plan: %v", err)
	}
	return plan.String()
}
