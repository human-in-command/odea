package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestEverySessionCodeLookupReturnsTheCurrentRelayPG(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	other := seed.id(`INSERT INTO users (login, display_name, email) VALUES ('bob', 'Bob', 'bob@example.test') RETURNING id`)
	if _, err := pool.Exec(ctx, `ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_code_key`); err != nil {
		t.Fatalf("let sessions share a code: %v", err)
	}
	relay := func(agent int64, code string) int64 {
		return seed.id(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, shade_slot)
			VALUES ($1, $2, 'claude-code', 'push', $3, $3, 1) RETURNING id`, agent, code, seed.now)
	}
	former, current := relay(seed.claude, "nalvo"), relay(seed.gemini, "nalvo")
	lineage := seed.id(`INSERT INTO session_lineages (current_session_id) VALUES ($1) RETURNING id`, current)
	old := relay(seed.claude, "pruve")
	if _, err := pool.Exec(ctx, `UPDATE sessions SET lineage_id = $1 WHERE id = ANY($2::bigint[])`, lineage, []int64{former, current, old}); err != nil {
		t.Fatalf("attach the relays: %v", err)
	}

	seed.handoff(former, current, "done")
	if _, err := pool.Exec(ctx, `UPDATE sessions SET shade_slot = 2 WHERE id = $1`, former); err != nil {
		t.Fatalf("shade the former relay: %v", err)
	}

	sessions := postgres.NewSessionRepo(pool)
	messaging := postgres.NewMessagingRepo(pool)

	byCode, err := sessions.GetSessionByCode(ctx, "NALVO")
	if err != nil || byCode.ID != current {
		t.Fatalf("GetSessionByCode = %d, %v, want %d", byCode.ID, err, current)
	}
	named, err := messaging.ResolveSessionByCode(ctx, seed.user, "nalvo")
	if err != nil || named.ID != current {
		t.Fatalf("ResolveSessionByCode = %d, %v, want %d", named.ID, err, current)
	}
	if _, err := messaging.ResolveSessionByCode(ctx, other, "nalvo"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another owner resolved the code: %v", err)
	}
	for _, code := range []string{"nalvo", "pruve"} {
		if _, got, err := messaging.FindSessionRecipient(ctx, code, seed.user); err != nil || got != current {
			t.Fatalf("FindSessionRecipient(%s) = %d, %v, want %d", code, got, err, current)
		}
	}
	relayed, moved, had, err := messaging.ResolveRelayToWrite(ctx, seed.user, old, "web-claude@laptop")
	if err != nil || !moved || !had || relayed.ID != current {
		t.Fatalf("ResolveRelayToWrite = %d, %v, %v, %v, want %d", relayed.ID, moved, had, err, current)
	}
	if _, moved, had, err := messaging.ResolveRelayToWrite(ctx, other, old, "docs-claude@laptop"); err != nil || moved || had {
		t.Fatalf("another owner or address reached the relay: %v, %v, %v", moved, had, err)
	}
	for _, handle := range []string{"", "web-claude@laptop", "web-gemini@laptop"} {
		found, err := postgres.NewOrchestrationRepo(pool).ListSessionPathCandidates(ctx, seed.user, "nalvo", handle)
		if err != nil || len(found) == 0 || found[0].ID != current {
			t.Fatalf("ListSessionPathCandidates(%q) = %+v, %v, want %d first", handle, found, err, current)
		}
	}
	shades, err := sessions.ListSessionShadesByCode(ctx, seed.user, []string{"nalvo"})
	if err != nil || shades["nalvo"] != 1 {
		t.Fatalf("ListSessionShadesByCode = %v, %v", shades, err)
	}
	takeovers, err := sessions.ListSessionTakeoversByCode(ctx, seed.user, []string{"nalvo"})
	if err != nil || len(takeovers) != 1 || takeovers[0].SuccessorID != current {
		t.Fatalf("ListSessionTakeoversByCode = %+v, %v", takeovers, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET role = 'lead' WHERE id = $1`, current); err != nil {
		t.Fatalf("name the current relay: %v", err)
	}
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('codes', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	names, err := messaging.ListThreadSessionNames(ctx, thread, []string{"nalvo"})
	if err != nil || names["web-gemini@laptop#nalvo"] != "lead" {
		t.Fatalf("ListThreadSessionNames = %v, %v", names, err)
	}
}
