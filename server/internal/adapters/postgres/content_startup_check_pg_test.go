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

	// Damaged first row followed by a good row in the same table -> starts.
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

	// NULL owner on permission_requests (no machine) counts as unopened, not a DB read error.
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
