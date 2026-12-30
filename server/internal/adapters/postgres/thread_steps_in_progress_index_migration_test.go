package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestThreadStepsInProgressIndexMigration000129(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000129_")); err != nil {
		t.Fatalf("migrate pre-000129: %v", err)
	}

	var userID, machineID, agentID, threadA, threadB int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@odea.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'alice-dev', 'demo') RETURNING id`, machineID)
	seed(&threadA, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Steps thread A', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&threadB, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Steps thread B', $1, $2, 'personal') RETURNING id`, userID, agentID)

	older := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

	var aDone, aNewest, aOlder, aNullStatusAt, bFirst, bSecond int64
	seed(&aDone, `INSERT INTO thread_steps (thread_id, body, status, added_by, status_at) VALUES ($1, 'Already done', 'done', $2, $3) RETURNING id`, threadA, agentID, older)
	seed(&aNewest, `INSERT INTO thread_steps (thread_id, body, status, added_by, status_at) VALUES ($1, 'Newest in progress', 'in_progress', $2, $3) RETURNING id`, threadA, agentID, newer)
	seed(&aOlder, `INSERT INTO thread_steps (thread_id, body, status, added_by, status_at) VALUES ($1, 'Older in progress', 'in_progress', $2, $3) RETURNING id`, threadA, agentID, older)
	seed(&aNullStatusAt, `INSERT INTO thread_steps (thread_id, body, status, added_by, status_at) VALUES ($1, 'Null status_at in progress', 'in_progress', $2, NULL) RETURNING id`, threadA, agentID)

	seed(&bFirst, `INSERT INTO thread_steps (thread_id, body, status, added_by, status_at) VALUES ($1, 'Same time first', 'in_progress', $2, $3) RETURNING id`, threadB, agentID, newer)
	seed(&bSecond, `INSERT INTO thread_steps (thread_id, body, status, added_by, status_at) VALUES ($1, 'Same time second', 'in_progress', $2, $3) RETURNING id`, threadB, agentID, newer)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000129: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000129_thread_steps_in_progress_index.sql")
	if err != nil {
		t.Fatalf("read 000129: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000129: %v", err)
	}

	var totalRows int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM thread_steps WHERE thread_id IN ($1, $2)`, threadA, threadB).Scan(&totalRows); err != nil {
		t.Fatalf("count thread_steps: %v", err)
	}
	if totalRows != 6 {
		t.Fatalf("expected all 6 rows preserved, got %d", totalRows)
	}

	checkStatus := func(id int64, want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, `SELECT status FROM thread_steps WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatalf("read status for step %d: %v", id, err)
		}
		if got != want {
			t.Fatalf("step %d status = %q, want %q", id, got, want)
		}
	}
	checkStatus(aDone, "done")
	checkStatus(aNewest, "in_progress")
	checkStatus(aOlder, "to_discuss")
	checkStatus(aNullStatusAt, "to_discuss")
	checkStatus(bFirst, "to_discuss")
	checkStatus(bSecond, "in_progress")

	var indexExists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'ux_thread_steps_in_progress'
		)
	`).Scan(&indexExists); err != nil {
		t.Fatalf("check ux_thread_steps_in_progress: %v", err)
	}
	if !indexExists {
		t.Fatal("ux_thread_steps_in_progress index must exist after 000129")
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_steps (thread_id, body, status, added_by)
		VALUES ($1, 'Second active step', 'in_progress', $2)
	`, threadA, agentID); err == nil {
		t.Fatal("expected unique index violation on second in_progress step in thread A")
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_steps (thread_id, body, status, added_by)
		VALUES ($1, 'Another planned step', 'to_discuss', $2)
	`, threadA, agentID); err != nil {
		t.Fatalf("insert to_discuss step after 000129: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
}
