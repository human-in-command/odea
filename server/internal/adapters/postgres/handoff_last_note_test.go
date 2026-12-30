package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestHandoffLastKnownNoteAcrossCreditSwitchesPG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ring := mustRing(t, "v1", 0x44, nil)
	repo := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
	now := time.Now().UTC().Truncate(time.Second)

	id := func(query string, args ...any) int64 {
		t.Helper()
		var out int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&out); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return out
	}
	owner := id(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('lastnote', 'Last Note', 'lastnote@example.test', TRUE, $1) RETURNING id`, now)
	machine := id(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'note-host', 'machine', $2) RETURNING id`, owner, now)
	agent := id(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'gemini', 'note-worker', 'example/repo', $2, $2) RETURNING id`, machine, now)

	session := func(code string) int64 {
		return id(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'gemini', 'push', $3, $3) RETURNING id`, agent, code, now)
	}
	relay := func(sealed bool, src, dst int64, note string, creditSwitch bool, when time.Time) {
		var keyID *string
		if sealed {
			var err error
			note, keyID, err = domain.WriteStoredContent(domain.ContentEncryptionOn, ring,
				domain.OwnerContentScope("handoffs", "handoff_note", owner), note)
			if err != nil || keyID == nil {
				t.Fatalf("seal note: %v", err)
			}
		}
		handoff := id(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
				owner_user_id, handoff_note, content_key_id, credit_switch, reason, requested_at, deposited_at, done_at, trigger_kind)
			VALUES ($1, $2, 'done', 'operator', 'Odea', $3, $4, $5, $6, '', $7, $7, $7, 'auto') RETURNING id`,
			src, agent, owner, note, keyID, creditSwitch, when)
		id(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
			VALUES ('odea/host.session.spawn', $1, 'operator', 'Odea', 1, 'done', $2::jsonb, $3) RETURNING id`,
			dst, fmt.Sprintf(`{"handoff_id":%d,"original_brief":"Phase 1"}`, handoff), when)
	}

	for name, sealed := range map[string]bool{"clr0": false, "sld0": true} {
		notedAt := now.Add(-3 * time.Hour)
		first, second, third, fourth := session(name+"1"), session(name+"2"), session(name+"3"), session(name+"4")
		relay(sealed, first, second, "Phase 2 state.", false, notedAt)
		relay(sealed, second, third, "rescue instruction", true, now.Add(-2*time.Hour))
		relay(sealed, third, fourth, "rescue instruction", true, now.Add(-time.Hour))

		note, gotAt, err := repo.ResolveHandoffLastKnownNote(ctx, fourth)
		if err != nil || note != "Phase 2 state." || !gotAt.Equal(notedAt) {
			t.Fatalf("%s: got %q at %v (%v)", name, note, gotAt, err)
		}
		note, gotAt, err = repo.ResolveHandoffLastKnownNote(ctx, first)
		if err != nil || note != "" || !gotAt.IsZero() {
			t.Fatalf("%s: a root session has no note, got %q at %v (%v)", name, note, gotAt, err)
		}
	}
}
