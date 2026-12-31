package postgres_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestListForYouHistoryEntrySessionEndEncryptedPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	ring, err := domain.NewSecretKeyRing("enc-test", bytes.Repeat([]byte{0x41}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("secret key ring: %v", err)
	}

	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('enc_owner', 'Enc Owner', 'enc@example.test', 'active', $1) RETURNING id
	`, now)

	machineID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'enc-box', 'machine', $2) RETURNING id
	`, userID, now)

	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'enc-agent', 'claude-code', 'perso/odea') RETURNING id
	`, machineID)

	session := func(code string) int64 {
		return pgSeedOne(t, ctx, pool, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'push', $3, $3) RETURNING id
		`, agentID, code, now)
	}
	targetID := session("enc-target")
	requesterID := session("enc-requester")

	sealed, err := domain.SealContent(ring, domain.OwnerContentScope("session_termination_requests", "reason", userID), "The work is done.")
	if err != nil {
		t.Fatalf("seal reason: %v", err)
	}

	endID := pgSeedOne(t, ctx, pool, `
		INSERT INTO session_termination_requests (owner_user_id, target_session_id, requester_session_id, reason, content_key_id, state, closed_at, answered_by)
		VALUES ($1, $2, $3, $4, $5, 'approved', $6, $1) RETURNING id
	`, userID, targetID, requesterID, sealed.Value, sealed.KeyID, now)

	uiRepo := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
	entries, err := uiRepo.ListForYouHistoryEntries(ctx, userID, 50, now)
	if err != nil {
		t.Fatalf("ListForYouHistoryEntries: %v", err)
	}

	for _, e := range entries {
		if e.Kind == apiv3.ForYouHistoryKindSessionEnd && e.ID == endID {
			if e.Detail != "The work is done." {
				t.Fatalf("session end detail = %q, want %q", e.Detail, "The work is done.")
			}
			return
		}
	}
	t.Fatalf("session end %d not found in history entries: %+v", endID, entries)
}
