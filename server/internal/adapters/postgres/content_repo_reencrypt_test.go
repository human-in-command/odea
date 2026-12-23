package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

// TestReencryptSecretPayloads replaces the key over several batches of stored
// payloads, leaves the unreadable one as it is, and never brings an erased one
// back.
func TestReencryptSecretPayloads(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	const total = 205

	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := seedID(`INSERT INTO users (login, display_name, email, state) VALUES ('key-owner', 'Key Owner', 'key@example.test', 'active') RETURNING id`)
	machID := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('key-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	agentID := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'key-agent', 'claude-code', 'repo-key', $2, $2) RETURNING id`, machID, now)
	threadID := seedID(`INSERT INTO threads (subject, created_by, scope, owner_user_id, created_at, last_activity_at)
		VALUES ('Keys', $1, 'personal', $2, $3, $3) RETURNING id`, agentID, userID, now)

	ring := func(keyID, key, former string) domain.SecretKeyRing {
		r, err := domain.NewSecretKeyRingFromHex(keyID, strings.Repeat(key, 32))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.AddFormerKeys(former); err != nil {
			t.Fatal(err)
		}
		return r
	}
	oldRing := ring("v1", "a1", "")
	ids := make([]int64, 0, total)
	for range total {
		messageID := seedID(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
			VALUES ($1, $2, 'message', $3, 'secret', $4) RETURNING id`, threadID, userID, agentID, now)
		secretID := seedID(`INSERT INTO secrets (message_id, thread_id, entrusted_by, entrusted_at, expires_at, recipient_count)
			VALUES ($1, $2, $3, $4, $5, 1) RETURNING id`, messageID, threadID, agentID, now, now.Add(time.Hour))
		env, err := domain.SealSecret(oldRing, domain.SecretAAD(threadID), []byte("payload"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO secret_plaintexts (secret_id, ciphertext, nonce, key_id) VALUES ($1, $2, $3, $4)`,
			secretID, env.Ciphertext, env.Nonce, env.KeyID); err != nil {
			t.Fatalf("seed payload: %v", err)
		}
		ids = append(ids, secretID)
	}
	unreadable, erased := ids[0], ids[1]
	if _, err := pool.Exec(ctx, `UPDATE secret_plaintexts SET key_id = 'lost' WHERE secret_id = $1`, unreadable); err != nil {
		t.Fatalf("lose a key: %v", err)
	}

	repo := postgres.NewContentRepo(pool)
	newRing := ring("v2", "b2", "v1:"+strings.Repeat("a1", 32))

	// A write aimed at another key id, or at an erased payload, changes nothing.
	moved, err := domain.SealSecret(newRing, domain.SecretAAD(threadID), []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	if written, err := repo.ReplaceSecretEnvelope(ctx, erased, "v0", moved); err != nil || written {
		t.Fatalf("replace under another key id: written=%v, %v", written, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM secret_plaintexts WHERE secret_id = $1`, erased); err != nil {
		t.Fatalf("erase: %v", err)
	}
	if written, err := repo.ReplaceSecretEnvelope(ctx, erased, "v1", moved); err != nil || written {
		t.Fatalf("replace an erased payload: written=%v, %v", written, err)
	}

	pass := contentapp.NewReencryptor(postgres.NewTxManager(pool), repo, newRing)
	for run, want := range []contentapp.ReencryptReport{
		{Resealed: total - 2, Unreadable: 1},
		{Current: total - 2, Unreadable: 1},
	} {
		report, err := pass.Run(ctx)
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if report != want {
			t.Fatalf("run %d = %+v, want %+v", run, report, want)
		}
	}

	counts := map[string]int{}
	rows, err := pool.Query(ctx, `SELECT ciphertext, nonce, key_id FROM secret_plaintexts`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	alone := ring("v2", "b2", "")
	for rows.Next() {
		var env domain.SecretEnvelope
		if err := rows.Scan(&env.Ciphertext, &env.Nonce, &env.KeyID); err != nil {
			t.Fatal(err)
		}
		counts[env.KeyID]++
		if env.KeyID == "v2" {
			if _, err := domain.OpenSecret(alone, domain.SecretAAD(threadID), env); err != nil {
				t.Fatalf("open with the new key alone: %v", err)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if counts["v2"] != total-2 || counts["lost"] != 1 || len(counts) != 2 {
		t.Fatalf("payloads by key = %v", counts)
	}
}
