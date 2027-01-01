package postgres_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestVerifyConfiguredKeysOpenStoredContent(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate DB: %v", err)
	}

	now := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('startup_u', 'Startup User', 'startup@example.test', 'active', $1) RETURNING id
	`, now)
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'startupbox', 'machine', $2) RETURNING id
	`, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'startup-agent', 'codex', 'perso/odea') RETURNING id
	`, machID)
	threadID := pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Plain thread', $1, 'personal', $2) RETURNING id
	`, agentID, userID)

	ephemeral, err := domain.NewEphemeralSecretKeyRing("v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyEphemeral, ephemeral, nil); err != nil {
		t.Fatalf("plain DB without key must start, got: %v", err)
	}

	ringV1, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	wrongV1, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("c3", 32))
	if err != nil {
		t.Fatal(err)
	}
	ringV2Only, err := domain.NewSecretKeyRingFromHex("v2", strings.Repeat("b2", 32))
	if err != nil {
		t.Fatal(err)
	}
	ringV2WithV1, err := domain.NewSecretKeyRingFromHex("v2", strings.Repeat("b2", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := ringV2WithV1.AddFormerKeys("v1:" + strings.Repeat("a1", 32)); err != nil {
		t.Fatal(err)
	}

	sealedTitle, err := domain.SealContent(ringV1, domain.OwnerContentScope("presets", "title", userID), "Secret preset")
	if err != nil {
		t.Fatal(err)
	}
	sealedBody, err := domain.SealContent(ringV1, domain.OwnerContentScope("presets", "content", userID), "Preset body")
	if err != nil {
		t.Fatal(err)
	}
	presetID := pgSeedOne(t, ctx, pool, `
		INSERT INTO presets (owner_user_id, title, content, place, content_key_id)
		VALUES ($1, $2, $3, 'thread', $4) RETURNING id
	`, userID, sealedTitle.Value, sealedBody.Value, sealedTitle.KeyID)

	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyEphemeral, ephemeral, nil); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
		t.Fatalf("encrypted presets without key = %v, want error naming ODEA_SECRET_KEY", err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV2Only, nil); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
		t.Fatalf("encrypted presets with wrong key id = %v, want error naming ODEA_SECRET_KEY", err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, wrongV1, nil); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
		t.Fatalf("encrypted presets with wrong key bytes = %v, want error naming ODEA_SECRET_KEY", err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, nil); err != nil {
		t.Fatalf("encrypted presets with matching key = %v, want nil", err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV2WithV1, nil); err != nil {
		t.Fatalf("encrypted presets with rotated ring = %v, want nil", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM presets WHERE id = $1`, presetID); err != nil {
		t.Fatal(err)
	}

	sealedMsg, err := domain.SealContent(ringV1, domain.ThreadContentScope("messages", "content", threadID), "Encrypted message")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content, content_key_id)
		VALUES ($1, $2, $3, 'message', $4, $5)
	`, threadID, userID, agentID, sealedMsg.Value, sealedMsg.KeyID); err != nil {
		t.Fatalf("seed encrypted message: %v", err)
	}

	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyEphemeral, ephemeral, nil); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
		t.Fatalf("encrypted messages without key = %v, want error naming ODEA_SECRET_KEY", err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, nil); err != nil {
		t.Fatalf("encrypted messages with matching key = %v, want nil", err)
	}

	ringV1WithV2, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := ringV1WithV2.AddFormerKeys("v2:" + strings.Repeat("b2", 32)); err != nil {
		t.Fatal(err)
	}
	sealedMsgV2, err := domain.SealContent(ringV2Only, domain.ThreadContentScope("messages", "content", threadID), "Encrypted message v2")
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range []struct {
		name  string
		first domain.SealedContent
		then  domain.SealedContent
	}{
		{name: "v1_then_v2", first: sealedMsg, then: sealedMsgV2},
		{name: "v2_then_v1", first: sealedMsgV2, then: sealedMsg},
	} {
		if _, err := pool.Exec(ctx, `DELETE FROM messages WHERE thread_id = $1`, threadID); err != nil {
			t.Fatal(err)
		}
		for _, item := range []domain.SealedContent{order.first, order.then} {
			if _, err := pool.Exec(ctx, `
				INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content, content_key_id)
				VALUES ($1, $2, $3, 'message', $4, $5)
			`, threadID, userID, agentID, item.Value, item.KeyID); err != nil {
				t.Fatalf("%s seed message: %v", order.name, err)
			}
		}
		if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV2Only, nil); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_FORMER_KEYS") {
			t.Fatalf("%s without v1 former key = %v, want error naming ODEA_SECRET_FORMER_KEYS", order.name, err)
		}
		if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, nil); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_FORMER_KEYS") {
			t.Fatalf("%s without v2 key = %v, want error naming ODEA_SECRET_FORMER_KEYS", order.name, err)
		}
		if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV2WithV1, nil); err != nil {
			t.Fatalf("%s with v2+v1 = %v, want nil", order.name, err)
		}
		if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1WithV2, nil); err != nil {
			t.Fatalf("%s with v1+v2 = %v, want nil", order.name, err)
		}
	}

	if _, err := pool.Exec(ctx, `DELETE FROM messages WHERE thread_id = $1`, threadID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content, content_key_id)
		VALUES ($1, $2, $3, 'message', $4, $5)
	`, threadID, userID, agentID, sealedMsg.Value, sealedMsg.KeyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO decisions (thread_id, kind, text, author_agent, content_key_id)
		VALUES ($1, 'decision', 'corrupted-not-base64', $2, 'v1')
	`, threadID, agentID); err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	warnLogger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, warnLogger); err != nil {
		t.Fatalf("damaged row in first table + good row in another must start, got: %v", err)
	}
	logged := logBuf.String()
	if !strings.Contains(logged, "decisions") || !strings.Contains(logged, "v1") {
		t.Fatalf("expected warning naming decisions and v1, got: %s", logged)
	}
	if strings.Contains(logged, "corrupted-not-base64") {
		t.Fatalf("warning must never log content: %s", logged)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE messages SET content = 'also-corrupted' WHERE thread_id = $1
	`, threadID); err != nil {
		t.Fatal(err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, warnLogger); err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
		t.Fatalf("all unreadable rows = %v, want error naming ODEA_SECRET_KEY", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM decisions WHERE thread_id = $1`, threadID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content, content_key_id)
		VALUES ($1, $2, $3, 'message', $4, $5)
	`, threadID, userID, agentID, sealedMsg.Value, sealedMsg.KeyID); err != nil {
		t.Fatal(err)
	}
	if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, warnLogger); err != nil {
		t.Fatalf("damaged first row + good second row in same table must start, got: %v", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM messages WHERE thread_id = $1`, threadID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE permission_requests DROP CONSTRAINT permission_requests_machine_id_fkey`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE permission_requests DROP CONSTRAINT permission_requests_session_id_fkey`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO permission_requests (request_id, machine_id, session_id, kind, tool, state, since, expires_on, input, content_key_id, created_at)
		VALUES ('perm-null-owner', 999999, 999999, 'tool', 'bash', 'open', $1, $2, '"sealed-json"', 'v1', $1)
	`, now, now.Add(time.Hour)); err != nil {
		t.Fatalf("seed permission_request with missing machine: %v", err)
	}
	err = postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, warnLogger)
	if err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
		t.Fatalf("NULL owner row = %v, want error naming ODEA_SECRET_KEY", err)
	}
}

func TestVerifyConfiguredKeysProbesAll28TablesIndividually(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate DB: %v", err)
	}

	now := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('probe28_u', 'Probe 28', 'probe28@example.test', 'active', $1) RETURNING id
	`, now)
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'probe28box', 'machine', $2) RETURNING id
	`, userID, now)
	orgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO organizations (name, state) VALUES ('Probe 28 Org', 'active') RETURNING id
	`)
	teamID := pgSeedOne(t, ctx, pool, `
		INSERT INTO teams (organization_id, name, is_default) VALUES ($1, 'Probe 28 Team', TRUE) RETURNING id
	`, orgID)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'probe28-agent', 'codex', 'perso/odea') RETURNING id
	`, machID)
	sessID := pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'prb28', 'codex', 'push', $2, $2) RETURNING id
	`, agentID, now)
	threadID := pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Plain base thread', $1, 'personal', $2) RETURNING id
	`, agentID, userID)
	msgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content)
		VALUES ($1, $2, $3, 'request', 'Plain request') RETURNING id
	`, threadID, userID, agentID)
	deckID := pgSeedOne(t, ctx, pool, `
		INSERT INTO decks (thread_id, title, owner_agent, state)
		VALUES ($1, 'Plain deck', $2, 'draft') RETURNING id
	`, threadID, agentID)
	blockID := pgSeedOne(t, ctx, pool, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', 'Plain block', 1, $3, $3, $3) RETURNING id
	`, deckID, threadID, agentID)

	ringV1, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	wrongV1, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("c3", 32))
	if err != nil {
		t.Fatal(err)
	}

	sealText := func(scope domain.ContentScope, plain string) domain.SealedContent {
		t.Helper()
		sealed, sealErr := domain.SealContent(ringV1, scope, plain)
		if sealErr != nil {
			t.Fatalf("seal %s.%s: %v", scope.Table, scope.Column, sealErr)
		}
		return sealed
	}
	sealJSON := func(scope domain.ContentScope, plainJSON string) domain.SealedContent {
		t.Helper()
		sealed, sealErr := domain.SealContentJSON(ringV1, scope, []byte(plainJSON))
		if sealErr != nil {
			t.Fatalf("seal json %s.%s: %v", scope.Table, scope.Column, sealErr)
		}
		return sealed
	}
	sealJSONClear := func(scope domain.ContentScope, plainJSON string, clearKeys ...string) ([]byte, string) {
		t.Helper()
		raw, keyID, sealErr := domain.WriteStoredContentJSONWithClearKeys(domain.ContentEncryptionOn, ringV1, scope, []byte(plainJSON), clearKeys)
		if sealErr != nil || keyID == nil {
			t.Fatalf("seal clear json %s.%s: %v", scope.Table, scope.Column, sealErr)
		}
		return raw, *keyID
	}

	type tableCase struct {
		name  string
		setup func(t *testing.T) (cleanup func())
	}

	cases := []tableCase{
		{
			name: "actions",
			setup: func(t *testing.T) func() {
				raw, keyID := sealJSONClear(domain.OwnerContentScope("actions", "parameters", userID), `{"role":"dev","secret":"v"}`, "role")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO actions (type, target_session_id, requester_kind, requester_agent_id, requester_handle, depth, state, parameters, requested_at, content_key_id)
					VALUES ($1, $2, 'agent', $3, 'probe28-agent', 1, 'requested', $4, $5, $6) RETURNING id
				`, string(domain.ActionTypeSessionSpawn), sessID, agentID, raw, now, keyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM actions WHERE id = $1`, id) }
			},
		},
		{
			name: "structures",
			setup: func(t *testing.T) func() {
				sealedName := sealText(domain.OwnerContentScope("structures", "name", userID), "Support")
				sealedPurpose := sealText(domain.OwnerContentScope("structures", "purpose", userID), "Answers customers")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO structures (owner_user_id, name, purpose, content_key_id) VALUES ($1, $2, $3, $4) RETURNING id
				`, userID, sealedName.Value, sealedPurpose.Value, sealedName.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM structures WHERE id = $1`, id) }
			},
		},
		{
			name: "structure_versions",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.OwnerContentScope("structure_versions", "plan", userID), "{}")
				structureID := pgSeedOne(t, ctx, pool, `INSERT INTO structures (owner_user_id, name, purpose) VALUES ($1, 'Support', 'Answers') RETURNING id`, userID)
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO structure_versions (structure_id, number, plan, content_key_id) VALUES ($1, 1, $2, $3) RETURNING id
				`, structureID, sealed.Value, sealed.KeyID)
				return func() {
					_, _ = pool.Exec(ctx, `DELETE FROM structure_versions WHERE id = $1`, id)
					_, _ = pool.Exec(ctx, `DELETE FROM structures WHERE id = $1`, structureID)
				}
			},
		},
		{
			name: "crews",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.OwnerContentScope("crews", "name", userID), "Shop")
				structureID := pgSeedOne(t, ctx, pool, `INSERT INTO structures (owner_user_id, name, purpose) VALUES ($1, 'Support', 'Answers') RETURNING id`, userID)
				versionID := pgSeedOne(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, plan) VALUES ($1, 1, '{}') RETURNING id`, structureID)
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO crews (structure_id, version_number, name, mode, content_key_id) VALUES ($1, 1, $2, 'observe', $3) RETURNING id
				`, structureID, sealed.Value, sealed.KeyID)
				return func() {
					_, _ = pool.Exec(ctx, `DELETE FROM crews WHERE id = $1`, id)
					_, _ = pool.Exec(ctx, `DELETE FROM structure_versions WHERE id = $1`, versionID)
					_, _ = pool.Exec(ctx, `DELETE FROM structures WHERE id = $1`, structureID)
				}
			},
		},
		{
			name: "session_termination_requests",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.OwnerContentScope("session_termination_requests", "reason", userID), "Stuck session")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO session_termination_requests (owner_user_id, target_session_id, requester_session_id, reason, content_key_id)
					VALUES ($1, $2, $2, $3, $4) RETURNING id
				`, userID, sessID, sealed.Value, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM session_termination_requests WHERE id = $1`, id) }
			},
		},
		{
			name: "agent_feedback",
			setup: func(t *testing.T) func() {
				sealedTitle := sealText(domain.OwnerContentScope("agent_feedback", "title", userID), "Feedback title")
				sealedDetail := sealText(domain.OwnerContentScope("agent_feedback", "detail", userID), "Feedback detail")
				sealedNote := sealText(domain.OwnerContentScope("agent_feedback", "triage_note", userID), "")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO agent_feedback (owner_user_id, session_id, actor_handle, category, title, detail, command, triage_note, content_key_id)
					VALUES ($1, $2, 'probe28-agent', 'bug', $3, $4, 'odea', $5, $6) RETURNING id
				`, userID, sessID, sealedTitle.Value, sealedDetail.Value, sealedNote.Value, sealedTitle.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM agent_feedback WHERE id = $1`, id) }
			},
		},
		{
			name: "attachments",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("attachments", "name", threadID), "secret.txt")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by, content_key_id)
					VALUES ($1, $2, 'text/plain', 10, $3, 'obj-probe-28', $4, $5) RETURNING id
				`, threadID, sealed.Value, strings.Repeat("00", 32), agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM attachments WHERE id = $1`, id) }
			},
		},
		{
			name: "block_proposals",
			setup: func(t *testing.T) func() {
				sealedContent := sealText(domain.ThreadContentScope("block_proposals", "content", threadID), "Proposed body")
				sealedReason := sealText(domain.ThreadContentScope("block_proposals", "reason", threadID), "Why")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO block_proposals (block_id, deck_id, thread_id, operation, content, reason, version_base, state, by_agent, content_key_id)
					VALUES ($1, $2, $3, 'edit', $4, $5, 1, 'open', $6, $7) RETURNING id
				`, blockID, deckID, threadID, sealedContent.Value, sealedReason.Value, agentID, sealedContent.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM block_proposals WHERE id = $1`, id) }
			},
		},
		{
			name: "block_remarks",
			setup: func(t *testing.T) func() {
				sealedBody := sealText(domain.ThreadContentScope("block_remarks", "body", threadID), "Remark body")
				sealedAnchor := sealJSON(domain.ThreadContentScope("block_remarks", "anchor", threadID), `{"quote":"line 1"}`)
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO block_remarks (block_id, deck_id, thread_id, round, body, by_agent, anchor, content_key_id)
					VALUES ($1, $2, $3, 1, $4, $5, $6, $7) RETURNING id
				`, blockID, deckID, threadID, sealedBody.Value, agentID, []byte(sealedAnchor.Value), sealedBody.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM block_remarks WHERE id = $1`, id) }
			},
		},
		{
			name: "block_versions",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("block_versions", "content", threadID), "Version body")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO block_versions (block_id, version, round, operation, content, position, archived, by_agent, content_key_id)
					VALUES ($1, 2, 1, 'edit', $2, 1, FALSE, $3, $4) RETURNING id
				`, blockID, sealed.Value, agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM block_versions WHERE id = $1`, id) }
			},
		},
		{
			name: "blocks",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("blocks", "content", threadID), "Encrypted block")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by, content_key_id)
					VALUES ($1, $2, 2, 'text', $3, 1, $4, $4, $4, $5) RETURNING id
				`, deckID, threadID, sealed.Value, agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM blocks WHERE id = $1`, id) }
			},
		},
		{
			name: "breadcrumbs_with_thread",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("breadcrumbs", "line", threadID), "Thread crumb")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO breadcrumbs (to_agent, thread_id, kind, line, content_key_id)
					VALUES ($1, $2, 'signal', $3, $4) RETURNING id
				`, agentID, threadID, sealed.Value, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM breadcrumbs WHERE id = $1`, id) }
			},
		},
		{
			name: "breadcrumbs_no_thread",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.OwnerContentScope("breadcrumbs", "line", userID), "Owner crumb")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO breadcrumbs (to_agent, thread_id, kind, line, content_key_id)
					VALUES ($1, NULL, 'signal', $2, $3) RETURNING id
				`, agentID, sealed.Value, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM breadcrumbs WHERE id = $1`, id) }
			},
		},
		{
			name: "decisions",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("decisions", "text", threadID), "Decision text")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO decisions (thread_id, kind, text, author_agent, content_key_id)
					VALUES ($1, 'decision', $2, $3, $4) RETURNING id
				`, threadID, sealed.Value, agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM decisions WHERE id = $1`, id) }
			},
		},
		{
			name: "deck_rounds",
			setup: func(t *testing.T) func() {
				sealedTitle := sealText(domain.ThreadContentScope("deck_rounds", "title", threadID), "Round 1")
				sealedPanels := sealJSON(domain.ThreadContentScope("deck_rounds", "panels", threadID), `[]`)
				if _, err := pool.Exec(ctx, `
					INSERT INTO deck_rounds (deck_id, round, title, nature, panels, content_key_id)
					VALUES ($1, 1, $2, 'read', $3, $4)
				`, deckID, sealedTitle.Value, []byte(sealedPanels.Value), sealedTitle.KeyID); err != nil {
					t.Fatalf("seed deck_rounds: %v", err)
				}
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM deck_rounds WHERE deck_id = $1 AND round = 1`, deckID) }
			},
		},
		{
			name: "decks",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("decks", "title", threadID), "Encrypted deck")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO decks (thread_id, title, owner_agent, state, content_key_id)
					VALUES ($1, $2, $3, 'draft', $4) RETURNING id
				`, threadID, sealed.Value, agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM decks WHERE id = $1`, id) }
			},
		},
		{
			name: "documents",
			setup: func(t *testing.T) func() {
				sealedTitle := sealText(domain.ThreadContentScope("documents", "title", threadID), "Doc title")
				sealedContent := sealText(domain.ThreadContentScope("documents", "content", threadID), "Doc body")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO documents (thread_id, title, content, created_by, content_key_id)
					VALUES ($1, $2, $3, $4, $5) RETURNING id
				`, threadID, sealedTitle.Value, sealedContent.Value, agentID, sealedTitle.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM documents WHERE id = $1`, id) }
			},
		},
		{
			name: "entry_requests",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("entry_requests", "reason", threadID), "Join reason")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, content_key_id)
					VALUES ($1, $2, $3, $4, $5) RETURNING id
				`, threadID, agentID, sessID, sealed.Value, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM entry_requests WHERE id = $1`, id) }
			},
		},
		{
			name: "gateway_proposals",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("gateway_proposals", "reason", threadID), "GW reason")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO gateway_proposals (thread_id, name, duration_h, include_history, requester_handle, reason, state, action, permissions, created_at, content_key_id)
					VALUES ($1, 'gw-probe28', 24, TRUE, 'probe28@box', $2, 'pending', 'create', 'read_write', $3, $4) RETURNING id
				`, threadID, sealed.Value, now, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM gateway_proposals WHERE id = $1`, id) }
			},
		},
		{
			name: "handoffs",
			setup: func(t *testing.T) func() {
				raw, keyID := sealJSONClear(domain.OwnerContentScope("handoffs", "parameters", userID), `{"role":"dev","secret":"note"}`, "role")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, parameters, requested_at, due_at, content_key_id)
					VALUES ($1, $2, 'handoff_note', 'agent', 'probe28-agent', $3, $4, $5, $6, $7) RETURNING id
				`, sessID, agentID, userID, raw, now, now.Add(time.Hour), keyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM handoffs WHERE id = $1`, id) }
			},
		},
		{
			name: "mandate_transfers",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("mandate_transfers", "line", threadID), "Mandate line")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO mandate_transfers (thread_id, to_agent, human_spoke_at, line, session_id, at, content_key_id)
					VALUES ($1, $2, $3, $4, $5, $3, $6) RETURNING id
				`, threadID, agentID, now, sealed.Value, sessID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM mandate_transfers WHERE id = $1`, id) }
			},
		},
		{
			name: "messages",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("messages", "content", threadID), "Msg body")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content, content_key_id)
					VALUES ($1, $2, $3, 'message', $4, $5) RETURNING id
				`, threadID, userID, agentID, sealed.Value, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM messages WHERE id = $1`, id) }
			},
		},
		{
			name: "pending_agent_invites",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("pending_agent_invites", "reason", threadID), "Invite reason")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO pending_agent_invites (thread_id, team_id, target_agent_id, owner_user_id, requester_handle, reason, state, created_at, content_key_id)
					VALUES ($1, $2, $3, $4, 'probe28-agent', $5, 'pending', $6, $7) RETURNING id
				`, threadID, teamID, agentID, userID, sealed.Value, now, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM pending_agent_invites WHERE id = $1`, id) }
			},
		},
		{
			name: "permission_requests",
			setup: func(t *testing.T) func() {
				sealed := sealJSON(domain.OwnerContentScope("permission_requests", "input", userID), `{"cmd":"ls"}`)
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO permission_requests (request_id, machine_id, session_id, kind, tool, state, since, expires_on, input, content_key_id, created_at)
					VALUES ('perm-probe28', $1, $2, 'tool', 'bash', 'open', $3, $4, $5, $6, $3) RETURNING id
				`, machID, sessID, now, now.Add(time.Hour), []byte(sealed.Value), sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM permission_requests WHERE id = $1`, id) }
			},
		},
		{
			name: "presets",
			setup: func(t *testing.T) func() {
				sealedTitle := sealText(domain.OwnerContentScope("presets", "title", userID), "Preset title")
				sealedContent := sealText(domain.OwnerContentScope("presets", "content", userID), "Preset content")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO presets (owner_user_id, title, content, place, content_key_id)
					VALUES ($1, $2, $3, 'thread', $4) RETURNING id
				`, userID, sealedTitle.Value, sealedContent.Value, sealedTitle.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM presets WHERE id = $1`, id) }
			},
		},
		{
			name: "request_statuses",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("request_statuses", "result", threadID), "Done result")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO request_statuses (message_id, agent_id, session_id, result, content_key_id)
					VALUES ($1, $2, $3, $4, $5) RETURNING id
				`, msgID, agentID, sessID, sealed.Value, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM request_statuses WHERE id = $1`, id) }
			},
		},
		{
			name: "secrets",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("secrets", "note", threadID), "Secret note")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO secrets (message_id, thread_id, note, entrusted_by, entrusted_at, expires_at, recipient_count, content_key_id)
					VALUES ($1, $2, $3, $4, $5, $6, 1, $7) RETURNING id
				`, msgID, threadID, sealed.Value, agentID, now, now.Add(time.Hour), sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM secrets WHERE id = $1`, id) }
			},
		},
		{
			name: "served_welcomes",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.OwnerContentScope("served_welcomes", "body", userID), "Welcome body")
				if _, err := pool.Exec(ctx, `
					INSERT INTO served_welcomes (session_id, tool, source, body, content_key_id, characters, bytes, max_characters, max_bytes, is_short, served_at)
					VALUES ($1, 'codex', 'session', $2, $3, 12, 12, 100, 100, TRUE, $4)
				`, sessID, sealed.Value, sealed.KeyID, now); err != nil {
					t.Fatalf("seed served_welcomes: %v", err)
				}
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM served_welcomes WHERE session_id = $1`, sessID) }
			},
		},
		{
			name: "sessions",
			setup: func(t *testing.T) func() {
				sealed := sealJSON(domain.OwnerContentScope("sessions", "task_contract", userID), `{"goal":"test"}`)
				if _, err := pool.Exec(ctx, `
					UPDATE sessions SET task_contract = $2, content_key_id = $3 WHERE id = $1
				`, sessID, []byte(sealed.Value), sealed.KeyID); err != nil {
					t.Fatalf("seed sessions task_contract: %v", err)
				}
				return func() {
					_, _ = pool.Exec(ctx, `UPDATE sessions SET task_contract = NULL, content_key_id = NULL WHERE id = $1`, sessID)
				}
			},
		},
		{
			name: "thread_pins",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("thread_pins", "note", threadID), "Pin note")
				if _, err := pool.Exec(ctx, `
					INSERT INTO thread_pins (user_id, thread_id, kind, note, content_key_id)
					VALUES ($1, $2, 'waiting', $3, $4)
				`, userID, threadID, sealed.Value, sealed.KeyID); err != nil {
					t.Fatalf("seed thread_pins: %v", err)
				}
				return func() {
					_, _ = pool.Exec(ctx, `DELETE FROM thread_pins WHERE user_id = $1 AND thread_id = $2`, userID, threadID)
				}
			},
		},
		{
			name: "thread_steps",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("thread_steps", "body", threadID), "Step body")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO thread_steps (thread_id, body, added_by, content_key_id)
					VALUES ($1, $2, $3, $4) RETURNING id
				`, threadID, sealed.Value, agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM thread_steps WHERE id = $1`, id) }
			},
		},
		{
			name: "threads",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("threads", "subject", threadID), "Encrypted subject")
				if _, err := pool.Exec(ctx, `
					UPDATE threads SET subject = $2, content_key_id = $3 WHERE id = $1
				`, threadID, sealed.Value, sealed.KeyID); err != nil {
					t.Fatalf("seed threads: %v", err)
				}
				return func() {
					_, _ = pool.Exec(ctx, `UPDATE threads SET subject = 'Plain base thread', content_key_id = NULL WHERE id = $1`, threadID)
				}
			},
		},
		{
			name: "wakeups",
			setup: func(t *testing.T) func() {
				sealed := sealText(domain.ThreadContentScope("wakeups", "body", threadID), "Wake body")
				id := pgSeedOne(t, ctx, pool, `
					INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, content_key_id)
					VALUES ($1, 1, $2, $3, $4, $3, $5, $6) RETURNING id
				`, threadID, sealed.Value, now, now.Add(time.Hour), agentID, sealed.KeyID)
				return func() { _, _ = pool.Exec(ctx, `DELETE FROM wakeups WHERE id = $1`, id) }
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cleanup := tc.setup(t)
			defer cleanup()
			if err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, ringV1, nil); err != nil {
				t.Fatalf("%s with matching key = %v, want nil", tc.name, err)
			}
			err := postgres.VerifyConfiguredKeysOpenStoredContent(ctx, pool, domain.ContentKeyLasting, wrongV1, nil)
			if err == nil || !strings.Contains(err.Error(), "ODEA_SECRET_KEY") {
				t.Fatalf("%s with wrong key = %v, want error naming ODEA_SECRET_KEY", tc.name, err)
			}
		})
	}
}
