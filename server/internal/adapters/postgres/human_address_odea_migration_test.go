package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestHumanAddressOdeaMigration000068 verifies that 000068 migrates virtual
// interface machines, human agents.repo, structured handle columns, event_data,
// system messages and breadcrumbs from @agora/agora to @odea/odea, leaves
// existing non-interface 'odea' machines and user/agent prose untouched, and is
// idempotent on rerun.
func TestHumanAddressOdeaMigration000068(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000068_")); err != nil {
		t.Fatalf("migrate pre-000068: %v", err)
	}

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	var aliceID, bobID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('alice', 'Alice', 'alice@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&aliceID); err != nil {
		t.Fatalf("seed alice: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('bob', 'Bob', 'bob@example.test', FALSE, $1) RETURNING id
	`, now).Scan(&bobID); err != nil {
		t.Fatalf("seed bob: %v", err)
	}

	var aliceIfaceMachID, alicePhysMachID, bobIfaceMachID, bobClashMachID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'agora', 'application', TRUE, TRUE, $2) RETURNING id
	`, aliceID, now).Scan(&aliceIfaceMachID); err != nil {
		t.Fatalf("seed alice interface machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'agora-laptop', 'machine', FALSE, FALSE, $2) RETURNING id
	`, aliceID, now).Scan(&alicePhysMachID); err != nil {
		t.Fatalf("seed alice physical machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'agora', 'application', FALSE, TRUE, $2) RETURNING id
	`, bobID, now).Scan(&bobIfaceMachID); err != nil {
		t.Fatalf("seed bob interface machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'odea', 'machine', FALSE, FALSE, $2) RETURNING id
	`, bobID, now).Scan(&bobClashMachID); err != nil {
		t.Fatalf("seed bob pre-existing odea machine: %v", err)
	}

	var aliceHumanID, aliceWorkerID, bobHumanID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, user_id, created_at, last_seen_at)
		VALUES ($1, 'human', 'alice', 'agora', $2, $3, $3) RETURNING id
	`, aliceIfaceMachID, aliceID, now).Scan(&aliceHumanID); err != nil {
		t.Fatalf("seed alice human: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'worker', 'example/repo', $2, $2) RETURNING id
	`, alicePhysMachID, now).Scan(&aliceWorkerID); err != nil {
		t.Fatalf("seed alice worker: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, user_id, created_at, last_seen_at)
		VALUES ($1, 'human', 'bob', 'agora', $2, $3, $3) RETURNING id
	`, bobIfaceMachID, bobID, now).Scan(&bobHumanID); err != nil {
		t.Fatalf("seed bob human: %v", err)
	}

	var threadID, sysMsgID, proseMsgID, reqMsgID, docID, bcID, sessID, actionID, handoffID, gwID, tokID, auditID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope, goal, goal_reviewed_at, goal_reviewed_by, created_at)
		VALUES ('Migration test', $1, $2, 'personal', 'Keep @agora in goal', $3, 'alice@agora', $3) RETURNING id
	`, aliceID, aliceHumanID, now).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, event, content, event_data, deleted_at, deleted_by, deleted_reason, archived_at, archived_by, created_at)
		VALUES ($1, $2, 'system', 'removed',
		        'alice@agora removed worker@agora-laptop from thread',
		        '{"qui":"alice@agora","goal":"Discuss @agora migration","with":["alice@agora","worker@agora-laptop"],"by":"agora"}'::jsonb,
		        $3, 'alice@agora', 'test', $3, 'bob@agora', $3)
		RETURNING id
	`, threadID, aliceID, now).Scan(&sysMsgID); err != nil {
		t.Fatalf("seed system message: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, 'Please keep alice@agora and @agora in discussion prose', $4)
		RETURNING id
	`, threadID, aliceID, aliceHumanID, now).Scan(&proseMsgID); err != nil {
		t.Fatalf("seed prose message: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, created_at)
		VALUES ($1, $2, 'request', $3, 'Should alice@agora appear in request prose?', '["Yes","No"]'::jsonb, $4)
		RETURNING id
	`, threadID, aliceID, aliceWorkerID, now).Scan(&reqMsgID); err != nil {
		t.Fatalf("seed request message: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO documents (thread_id, title, content, created_by, archived_at, archived_by, created_at)
		VALUES ($1, 'Spec', 'Document prose referencing alice@agora', $2, $3, 'alice@agora', $3)
		RETURNING id
	`, threadID, aliceHumanID, now).Scan(&docID); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO breadcrumbs (to_agent, thread_id, kind, line, from_agent, created_at)
		VALUES ($1, $2, 'reaction', 'alice@agora reacted 👍 on #1', $3, $4)
		RETURNING id
	`, aliceWorkerID, threadID, aliceHumanID, now).Scan(&bcID); err != nil {
		t.Fatalf("seed breadcrumb: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'm6601', 'claude-code', 'poll', $2, $2) RETURNING id
	`, aliceWorkerID, now).Scan(&sessID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, result, requested_at)
		VALUES ('odea/permission.wait', $1, 'operator', 'agora', 1, 'done', '{"by":"agora","actor":"alice@agora"}'::jsonb, $2)
		RETURNING id
	`, sessID, now).Scan(&actionID); err != nil {
		t.Fatalf("seed action: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, handoff_note, requested_at, done_at)
		VALUES ($1, $2, 'done', 'operator', 'alice@agora', 'keep alice@agora in handoff_note', $3, $3)
		RETURNING id
	`, sessID, aliceWorkerID, now).Scan(&handoffID); err != nil {
		t.Fatalf("seed handoff: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO gateways (thread_id, name, agent_id, salt, code_hash, token_hash, created_by, revoked_by_user, expires_at, created_at)
		VALUES ($1, 'guest-gw', $2, 'salt', repeat('c', 64), repeat('a', 64), 'alice@agora', 'bob@agora', $3, $4)
		RETURNING id
	`, threadID, aliceWorkerID, now.Add(time.Hour), now).Scan(&gwID); err != nil {
		t.Fatalf("seed gateway: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machine_tokens (machine_id, token_hash, issued_via, revoked_at, revoked_by, revoked_reason)
		VALUES ($1, repeat('b', 64), 'enrollment', $2, 'agora', 'machine retired')
		RETURNING id
	`, alicePhysMachID, now).Scan(&tokID); err != nil {
		t.Fatalf("seed machine_token: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO audit_log (at, actor_kind, action, object_type, object_id, details)
		VALUES ($1, 'service', 'test.event', 'action', $2, '{"by":"agora","actor":"alice@agora","note":"keep @agora"}'::jsonb)
		RETURNING id
	`, now, actionID).Scan(&auditID); err != nil {
		t.Fatalf("seed audit_log: %v", err)
	}

	assertMigrated := func(pass string) {
		t.Helper()
		var s string
		var b bool

		if err := pool.QueryRow(ctx, `SELECT name FROM machines WHERE id = $1`, aliceIfaceMachID).Scan(&s); err != nil || s != "odea" {
			t.Fatalf("[%s] alice interface machine = (%q, %v), want odea", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT name FROM machines WHERE id = $1`, alicePhysMachID).Scan(&s); err != nil || s != "agora-laptop" {
			t.Fatalf("[%s] alice physical machine = (%q, %v), want agora-laptop", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT name FROM machines WHERE id = $1`, bobIfaceMachID).Scan(&s); err != nil || s != "agora" {
			t.Fatalf("[%s] bob interface machine (with clash) = (%q, %v), want agora untouched", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT name, is_interface FROM machines WHERE id = $1`, bobClashMachID).Scan(&s, &b); err != nil || s != "odea" || b {
			t.Fatalf("[%s] bob pre-existing odea machine = (%q, iface=%v, %v), want (odea, false)", pass, s, b, err)
		}
		if err := pool.QueryRow(ctx, `SELECT repo FROM agents WHERE id = $1`, aliceHumanID).Scan(&s); err != nil || s != "odea" {
			t.Fatalf("[%s] alice human repo = (%q, %v), want odea", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT repo FROM agents WHERE id = $1`, bobHumanID).Scan(&s); err != nil || s != "odea" {
			t.Fatalf("[%s] bob human repo = (%q, %v), want odea", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT goal_reviewed_by FROM threads WHERE id = $1`, threadID).Scan(&s); err != nil || s != "alice@odea" {
			t.Fatalf("[%s] goal_reviewed_by = (%q, %v), want alice@odea", pass, s, err)
		}

		var evQui, evGoal, evWith0, evWith1, evBy, delBy, archBy string
		if err := pool.QueryRow(ctx, `
			SELECT content, event_data->>'qui', event_data->>'goal',
			       event_data->'with'->>0, event_data->'with'->>1, event_data->>'by',
			       deleted_by, archived_by
			FROM messages WHERE id = $1
		`, sysMsgID).Scan(&s, &evQui, &evGoal, &evWith0, &evWith1, &evBy, &delBy, &archBy); err != nil {
			t.Fatalf("[%s] read system message: %v", pass, err)
		}
		if s != "alice@odea removed worker@agora-laptop from thread" {
			t.Fatalf("[%s] system content = %q", pass, s)
		}
		if evQui != "alice@odea" || evGoal != "Discuss @agora migration" || evWith0 != "alice@odea" || evWith1 != "worker@agora-laptop" || evBy != "odea" {
			t.Fatalf("[%s] event_data = (%q, %q, %q, %q, %q)", pass, evQui, evGoal, evWith0, evWith1, evBy)
		}
		if delBy != "alice@odea" || archBy != "bob@odea" {
			t.Fatalf("[%s] deleted_by=%q archived_by=%q", pass, delBy, archBy)
		}

		if err := pool.QueryRow(ctx, `SELECT content FROM messages WHERE id = $1`, proseMsgID).Scan(&s); err != nil || s != "Please keep alice@agora and @agora in discussion prose" {
			t.Fatalf("[%s] prose message mutated: (%q, %v)", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT content FROM messages WHERE id = $1`, reqMsgID).Scan(&s); err != nil || s != "Should alice@agora appear in request prose?" {
			t.Fatalf("[%s] request message mutated: (%q, %v)", pass, s, err)
		}
		if err := pool.QueryRow(ctx, `SELECT content, archived_by FROM documents WHERE id = $1`, docID).Scan(&s, &archBy); err != nil || s != "Document prose referencing alice@agora" || archBy != "alice@odea" {
			t.Fatalf("[%s] document = (%q, archived_by=%q, %v)", pass, s, archBy, err)
		}
		if err := pool.QueryRow(ctx, `SELECT line FROM breadcrumbs WHERE id = $1`, bcID).Scan(&s); err != nil || s != "alice@odea reacted 👍 on #1" {
			t.Fatalf("[%s] breadcrumb line = (%q, %v)", pass, s, err)
		}
		var actBy, actActor string
		if err := pool.QueryRow(ctx, `SELECT requester_handle, result->>'by', result->>'actor' FROM actions WHERE id = $1`, actionID).Scan(&s, &actBy, &actActor); err != nil || s != "odea" || actBy != "odea" || actActor != "alice@odea" {
			t.Fatalf("[%s] action = (%q, %q, %q, %v)", pass, s, actBy, actActor, err)
		}
		if err := pool.QueryRow(ctx, `SELECT requester_handle FROM handoffs WHERE id = $1`, handoffID).Scan(&s); err != nil || s != "alice@odea" {
			t.Fatalf("[%s] handoff requester_handle = (%q, %v)", pass, s, err)
		}
		var gwCreated, gwRevoked string
		if err := pool.QueryRow(ctx, `SELECT created_by, revoked_by_user FROM gateways WHERE id = $1`, gwID).Scan(&gwCreated, &gwRevoked); err != nil || gwCreated != "alice@odea" || gwRevoked != "bob@odea" {
			t.Fatalf("[%s] gateway = (%q, %q, %v)", pass, gwCreated, gwRevoked, err)
		}
		if err := pool.QueryRow(ctx, `SELECT revoked_by FROM machine_tokens WHERE id = $1`, tokID).Scan(&s); err != nil || s != "odea" {
			t.Fatalf("[%s] machine_token revoked_by = (%q, %v)", pass, s, err)
		}
		var audBy, audActor, audNote string
		if err := pool.QueryRow(ctx, `SELECT details->>'by', details->>'actor', details->>'note' FROM audit_log WHERE id = $1`, auditID).Scan(&audBy, &audActor, &audNote); err != nil || audBy != "odea" || audActor != "alice@odea" || audNote != "keep @agora" {
			t.Fatalf("[%s] audit_log = (%q, %q, %q, %v)", pass, audBy, audActor, audNote, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000068 (pass 1): %v", err)
	}
	assertMigrated("pass 1")

	// MigrateFromFS skips versions already recorded, so replay the SQL text
	// itself to prove the migration is idempotent.
	sqlText, err := fs.ReadFile(migrations.FS, "000068_human_address_odea.sql")
	if err != nil {
		t.Fatalf("read 000068: %v", err)
	}
	if _, err := pool.Exec(ctx, string(sqlText)); err != nil {
		t.Fatalf("replay 000068 SQL (pass 2): %v", err)
	}
	assertMigrated("pass 2")
}
