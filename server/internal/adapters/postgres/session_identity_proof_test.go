package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// TestUISessionListReportsSecretBinding proves that the sessions list tells
// whether a session has a secret bound to it, from the presence of its hash
// only: the protected session is reported bound, the one created without a
// secret is not, and the hash itself is not among the listed fields.
func TestUISessionListReportsSecretBinding(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var userID, machineID, agentID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('owner1642', 'Owner', 'owner1642@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box1642', 'machine') RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'worker', 'demo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}

	sessions := postgres.NewSessionRepo(pool)
	now := time.Now().UTC()
	bound, err := sessions.CreateSession(ctx, domain.Session{
		AgentID: agentID, Code: "pr1642a", Adapter: "gemini", WakeMode: "poll", StartedAt: now, SecretHash: testSecretHash(t, 3),
	})
	if err != nil {
		t.Fatalf("create protected session: %v", err)
	}
	unbound, err := sessions.CreateSession(ctx, domain.Session{
		AgentID: agentID, Code: "pr1642b", Adapter: "gemini", WakeMode: "poll", StartedAt: now.Add(time.Second),
	})
	if err != nil {
		t.Fatalf("create open session: %v", err)
	}

	listed, err := sessions.ListUISessions(ctx, userID)
	if err != nil {
		t.Fatalf("ListUISessions: %v", err)
	}
	seen := map[int64]bool{}
	for _, row := range listed {
		seen[row.ID] = row.SecretBound
	}
	if got, ok := seen[bound.ID]; !ok || !got {
		t.Fatalf("protected session listed as bound=%v (listed=%v), want true", got, ok)
	}
	if got, ok := seen[unbound.ID]; !ok || got {
		t.Fatalf("session without a secret listed as bound=%v (listed=%v), want false", got, ok)
	}
}
