package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// testSecretHash derives the stored hash from a secret built from one fixed
// byte, so each call site gets a different, well-formed hash.
func testSecretHash(t *testing.T, fill byte) domain.SessionSecretHash {
	t.Helper()
	secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{fill}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	return domain.HashSessionSecret(secret)
}

// TestSessionSecretRepoWritesHashOnce proves that a session keeps the hash it
// was created with, that a session without one takes the first hash it is
// given, and that no later write replaces or erases a hash.
func TestSessionSecretRepoWritesHashOnce(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var userID, machineID, agentID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('owner83r', 'Owner', 'owner83r@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box83r', 'machine') RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'worker', 'demo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}

	sessions := postgres.NewSessionRepo(pool)
	secrets := postgres.NewSessionSecretRepo(pool)
	now := time.Now().UTC()
	first := testSecretHash(t, 1)
	second := testSecretHash(t, 2)

	protected, err := sessions.CreateSession(ctx, domain.Session{
		AgentID: agentID, Code: "pr83a", Adapter: "gemini", WakeMode: "poll", StartedAt: now, SecretHash: first,
	})
	if err != nil {
		t.Fatalf("create protected session: %v", err)
	}
	open, err := sessions.CreateSession(ctx, domain.Session{
		AgentID: agentID, Code: "pr83b", Adapter: "gemini", WakeMode: "poll", StartedAt: now.Add(time.Second),
	})
	if err != nil {
		t.Fatalf("create open session: %v", err)
	}

	readHash := func(id int64) domain.SessionSecretHash {
		t.Helper()
		detail, err := sessions.GetSessionByID(ctx, id)
		if err != nil {
			t.Fatalf("read session %d: %v", id, err)
		}
		encoded, err := json.Marshal(detail)
		if err != nil {
			t.Fatalf("encode session %d: %v", id, err)
		}
		if strings.Contains(string(encoded), string(detail.SecretHash)) && detail.SecretHash != "" {
			t.Fatalf("session %d JSON carries its hash", id)
		}
		return detail.SecretHash
	}

	if got := readHash(protected.ID); got != first {
		t.Fatalf("created hash = %q, want the one given at creation", got)
	}
	if got := readHash(open.ID); got != "" {
		t.Fatalf("session without a secret has hash %q, want empty", got)
	}

	written, err := secrets.SetSecretHashIfEmpty(ctx, open.ID, second)
	if err != nil || !written {
		t.Fatalf("first hash on an open session: written=%v err=%v, want true", written, err)
	}
	if got := readHash(open.ID); got != second {
		t.Fatalf("open session hash = %q, want the first one written", got)
	}

	written, err = secrets.SetSecretHashIfEmpty(ctx, open.ID, first)
	if err != nil || written {
		t.Fatalf("second hash on a bound session: written=%v err=%v, want false", written, err)
	}
	if got := readHash(open.ID); got != second {
		t.Fatalf("bound hash was replaced: %q, want %q", got, second)
	}

	written, err = secrets.SetSecretHashIfEmpty(ctx, protected.ID, second)
	if err != nil || written {
		t.Fatalf("hash over a created one: written=%v err=%v, want false", written, err)
	}
	if got := readHash(protected.ID); got != first {
		t.Fatalf("created hash was replaced: %q, want %q", got, first)
	}

	if _, err := secrets.SetSecretHashIfEmpty(ctx, 9999999, second); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing session: err=%v, want domain.ErrNotFound", err)
	}
	if _, err := secrets.SetSecretHashIfEmpty(ctx, open.ID, ""); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty hash: err=%v, want domain.ErrInvalidInput", err)
	}
}
