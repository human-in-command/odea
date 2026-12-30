package postgres_test

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestTypedJSONBLookupsMigration000117(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000117_")); err != nil {
		t.Fatalf("migrate pre-000117: %v", err)
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", query, err)
		}
		return id
	}

	userID := one(`INSERT INTO users (login, display_name, email) VALUES ('typed-jsonb', 'Typed', 'typed-jsonb@example.test') RETURNING id`)
	machineID := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'devbox', 'machine') RETURNING id`, userID)
	instID := one(`INSERT INTO installations (machine_id, tool) VALUES ($1, 'gemini') RETURNING id`, machineID)
	agentID := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'worker', 'demo') RETURNING id`, machineID)
	sessA := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'tj001', 'gemini', 'push', $2, $2) RETURNING id`, agentID, now)
	sessB := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'tj002', 'gemini', 'push', $2, $2) RETURNING id`, agentID, now)
	threadID := one(`INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at) VALUES ('Typed JSONB', $1, $2, 'open', 'personal', $3, $3) RETURNING id`, userID, agentID, now)
	deckID := one(`INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, 'Review Deck', $2) RETURNING id`, threadID, agentID)
	if _, err := pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent) VALUES ($1, $2, TRUE, 'edit', $3, $4) ON CONFLICT DO NOTHING`, deckID, threadID, now, agentID); err != nil {
		t.Fatalf("seed deck_threads: %v", err)
	}

	seedSpawn := func(result any) int64 {
		return one(`INSERT INTO actions (type, target_installation_id, requester_kind, requester_session_id, requester_handle, depth, state, result, requested_at, finished_at)
			VALUES ($1, $2, 'agent', $3, 'worker@devbox', 1, 'done', $4::jsonb, $5, $5) RETURNING id`,
			domain.ActionTypeSessionSpawn, instID, sessA, result, now)
	}
	actNumeric := seedSpawn(fmt.Sprintf(`{"session_id": %d}`, sessB))
	actWhitespace := seedSpawn(fmt.Sprintf(`{"session_id": " %d "}`, sessB))
	actOrphan := seedSpawn(`{"session_id": 999999999}`)
	actNonNumeric := seedSpawn(`{"session_id": "not-a-number"}`)
	actEmpty := seedSpawn(`{}`)
	actNull := seedSpawn(nil)

	waitLegacy := one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, 'operator', 'odea', 1, 'requested', '{"depuis":"2026-12-28T11:00:00Z","tool":"Bash"}'::jsonb, $3) RETURNING id`,
		domain.ActionTypePermissionWait, sessA, now)
	waitCanonical := one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, 'operator', 'odea', 1, 'requested', '{"depuis":"2026-12-28T10:00:00Z","since":"2026-12-28T11:30:00Z","tool":"Edit"}'::jsonb, $3) RETURNING id`,
		domain.ActionTypePermissionWait, sessB, now)

	handoffSwitch := one(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, parameters, handoff_note, requested_at, due_at, trigger_kind)
		VALUES ($1, $2, 'launch', 'operator', 'odea', $3, '{"credit_switch":true,"tool":"gemini"}'::jsonb, 'note', $4, $5, 'auto') RETURNING id`,
		sessA, agentID, userID, now, now.Add(15*time.Minute))
	handoffRegular := one(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, parameters, handoff_note, requested_at, done_at, trigger_kind)
		VALUES ($1, $2, 'done', 'agent', 'worker@devbox', $3, '{"credit_switch":false,"tool":"gemini"}'::jsonb, 'note', $4, $4, 'manual') RETURNING id`,
		sessB, agentID, userID, now)

	seedEvent := func(event, data string) int64 {
		return one(`INSERT INTO messages (thread_id, owner_user_id, kind, event, caused_by_agent, content, event_data, created_at)
			VALUES ($1, $2, 'system', $3, $4, 'ev', $5::jsonb, $6) RETURNING id`,
			threadID, userID, event, agentID, data, now)
	}
	msgFeedback := seedEvent("document", fmt.Sprintf(`{"document":%d,"travail":true,"retours":true,"round":1}`, deckID))
	msgDone := seedEvent("document", fmt.Sprintf(`{"document":%d,"travail":true,"fini":true,"round":2}`, deckID))
	msgFiles := seedEvent("document", fmt.Sprintf(`{"document":%d,"fichiers":3}`, deckID))
	msgGoalLegacy := seedEvent("goal", `{"reconfirme":true,"but":"Ship"}`)
	msgGoalConflict := seedEvent("goal", `{"confirmed":false,"reconfirme":true}`)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000117: %v", err)
	}

	for _, tc := range []struct {
		name string
		id   int64
		want *int64
	}{
		{"numeric", actNumeric, &sessB},
		{"whitespace string", actWhitespace, &sessB},
		{"orphan id", actOrphan, nil},
		{"non-numeric", actNonNumeric, nil},
		{"empty object", actEmpty, nil},
		{"null result", actNull, nil},
	} {
		var got *int64
		if err := pool.QueryRow(ctx, `SELECT result_session_id FROM actions WHERE id = $1`, tc.id).Scan(&got); err != nil {
			t.Fatalf("read result_session_id %s: %v", tc.name, err)
		}
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("%s: result_session_id = %v, want %v", tc.name, got, tc.want)
		}
	}

	var sw, reg bool
	if err := pool.QueryRow(ctx, `SELECT credit_switch FROM handoffs WHERE id = $1`, handoffSwitch).Scan(&sw); err != nil || !sw {
		t.Fatalf("handoffSwitch credit_switch = %v (err=%v), want true", sw, err)
	}
	if err := pool.QueryRow(ctx, `SELECT credit_switch FROM handoffs WHERE id = $1`, handoffRegular).Scan(&reg); err != nil || reg {
		t.Fatalf("handoffRegular credit_switch = %v (err=%v), want false", reg, err)
	}

	var legacySince, legacyDepuis, canonicalSince string
	if err := pool.QueryRow(ctx, `SELECT parameters->>'since', parameters->>'depuis' FROM actions WHERE id = $1`, waitLegacy).Scan(&legacySince, &legacyDepuis); err != nil {
		t.Fatalf("read waitLegacy: %v", err)
	}
	if legacySince != "2026-12-28T11:00:00Z" || legacyDepuis != "2026-12-28T11:00:00Z" {
		t.Errorf("waitLegacy since=%q depuis=%q, want both 2026-12-28T11:00:00Z", legacySince, legacyDepuis)
	}
	if err := pool.QueryRow(ctx, `SELECT parameters->>'since' FROM actions WHERE id = $1`, waitCanonical).Scan(&canonicalSince); err != nil || canonicalSince != "2026-12-28T11:30:00Z" {
		t.Errorf("waitCanonical since=%q (err=%v), want preserved 2026-12-28T11:30:00Z", canonicalSince, err)
	}

	for _, tc := range []struct {
		name  string
		msgID int64
		check string
	}{
		{"feedback", msgFeedback, `event_data->>'document_id' = event_data->>'document' AND event_data->>'deck' = 'true' AND event_data->>'feedback' = 'true' AND event_data->>'retours' = 'true'`},
		{"done", msgDone, `event_data->>'document_id' = event_data->>'document' AND event_data->>'deck' = 'true' AND event_data->>'done' = 'true' AND event_data->>'fini' = 'true'`},
		{"files", msgFiles, `event_data->>'document_id' = event_data->>'document' AND event_data->>'files' = '3' AND event_data->>'fichiers' = '3'`},
		{"goal legacy", msgGoalLegacy, `event_data->>'confirmed' = 'true' AND event_data->>'reconfirme' = 'true'`},
		{"goal conflict", msgGoalConflict, `event_data->>'confirmed' = 'true' AND event_data->>'reconfirme' = 'true'`},
	} {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT (`+tc.check+`) FROM messages WHERE id = $1`, tc.msgID).Scan(&ok); err != nil || !ok {
			t.Errorf("message %s (%d): check %q = %v (err=%v)", tc.name, tc.msgID, tc.check, ok, err)
		}
	}

	activity, err := postgres.NewMessagingRepo(pool).LoadThreadActivity(ctx, 0, nil)
	started := 0
	for _, e := range activity.Edges {
		if e.ResultSessionID != nil && *e.ResultSessionID == sessB {
			started++
		}
	}
	if err != nil || started != 2 {
		t.Errorf("spawn actions that started session %d = %d (err=%v), want 2", sessB, started, err)
	}
	if switches, err := postgres.NewWorkerRepo(pool).ListRecentCreditSwitches(ctx, userID, now.Add(-time.Hour)); err != nil || len(switches) != 1 {
		t.Errorf("ListRecentCreditSwitches = %d (err=%v), want 1", len(switches), err)
	}
	if exists, err := postgres.NewOrchestrationRepo(pool).PermissionWaitExistsForKey(ctx, sessA, "2026-12-28T11:00:00Z"); err != nil || !exists {
		t.Errorf("PermissionWaitExistsForKey = %v (err=%v), want true", exists, err)
	}
	if sends, err := postgres.NewContentRepo(pool).ListDeckSends(ctx, []int64{deckID}); err != nil || len(sends[deckID]) != 2 {
		t.Errorf("ListDeckSends = %v (err=%v), want 2 rounds", sends[deckID], err)
	}
	if _, _, _, found, err := postgres.NewContentRepo(pool).LockLastDeckFileMessage(ctx, threadID, agentID, deckID); err != nil || !found {
		t.Errorf("LockLastDeckFileMessage found=%v err=%v, want true", found, err)
	}

	for _, tc := range []struct{ table, index string }{
		{"actions", "ix_actions_result_session_id"},
		{"actions", "ix_actions_result_session_lineage"},
		{"actions", "ix_actions_target_session_lineage"},
		{"handoffs", "ix_handoffs_credit_switch_requested"},
		{"handoffs", "ix_handoffs_hibernated"},
	} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE tablename = $1 AND indexname = $2`, tc.table, tc.index).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s.%s count=%d err=%v, want 1", tc.table, tc.index, n, err)
		}
	}

	body, err := fs.ReadFile(migrations.FS, "000117_typed_jsonb_lookups.sql")
	if err != nil {
		t.Fatalf("read 000117: %v", err)
	}
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		upper := strings.ToUpper(trimmed)
		for _, forbidden := range []string{"CONCURRENTLY", "DROP TABLE", "DROP COLUMN"} {
			if strings.Contains(upper, forbidden) {
				t.Fatalf("000117 must not contain %s: %s", forbidden, trimmed)
			}
		}
	}
	if err := postgres.BackfillTypedJSONBColumns(ctx, pool); err != nil {
		t.Fatalf("re-run 000117: %v", err)
	}
}
