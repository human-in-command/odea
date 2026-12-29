package postgres_test

import (
	"context"
	"io/fs"
	"slices"
	"strconv"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestThreadTeamMembersMigration000126(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000126_")); err != nil {
		t.Fatalf("migrate pre-000126: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}

	ownerID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('tmown', 'Team Owner', 'tmown@example.test', FALSE, $1) RETURNING id`, now)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'tm-host', 'machine', $2) RETURNING id`, ownerID, now)
	agentID := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'worker', 'example/repo', $2, $2) RETURNING id`, machineID, now)
	session := func(code string) int64 {
		return insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'poll', $3, $3) RETURNING id`, agentID, code, now)
	}
	thread := func(subject string, createdBy int64) int64 {
		return insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
			VALUES ($1, $2, $3, $4, 'open', 'personal', $5, $4) RETURNING id`, subject, agentID, createdBy, now, ownerID)
	}

	lead := session("tm001")
	source, work := thread("Source", lead), thread("Work", lead)
	launch := func(sessionID, requester int64, originThread *int64, parameters string) int64 {
		actionID := insert(`INSERT INTO actions (type, target_session_id, origin_thread_id, requester_kind, requester_session_id,
				requester_handle, depth, state, parameters, requested_at)
			VALUES ($1, $2, $3, 'agent', $2, 'worker@tm-host', 1, 'done', $4::jsonb, $5) RETURNING id`,
			domain.ActionTypeSessionSpawn, requester, originThread, parameters, now)
		exec(`UPDATE sessions SET spawn_action_id = $1 WHERE id = $2`, actionID, sessionID)
		return actionID
	}
	params := func(originThread int64) string {
		return `{"level": "advanced", "origin_thread_id": ` + strconv.FormatInt(originThread, 10) + `}`
	}

	direct, nested := session("tm002"), session("tm003")
	successor, stranger := session("tm004"), session("tm005")
	launch(direct, lead, &work, params(source))
	launch(nested, direct, nil, `{"level": "expert"}`)
	launch(successor, lead, &source, `{}`)
	launch(stranger, lead, &work, `{}`)
	exec(`UPDATE sessions SET relaunch_of = $1, relaunch_state = 'restarted' WHERE id = $2`, direct, successor)
	exec(`UPDATE sessions SET ended_at = $1, end_reason = 'detached' WHERE id = $2`, now, direct)

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate 000126: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000126_actions_launched_from_thread.sql")
	if err != nil {
		t.Fatalf("read 000126: %v", err)
	}
	exec(string(body))

	members, err := postgres.NewSessionRepo(pool).ListThreadTeamMembers(ctx, source)
	if err != nil {
		t.Fatalf("ListThreadTeamMembers: %v", err)
	}
	var launched, outside []int64
	for _, member := range members {
		if !member.Launched {
			outside = append(outside, member.SessionID)
			continue
		}
		launched = append(launched, member.SessionID)
		if member.Open == (member.SessionID == direct) {
			t.Fatalf("member %d open = %v", member.SessionID, member.Open)
		}
		wantLevel := domain.CognitiveLevel("")
		if member.SessionID == nested {
			wantLevel = domain.CognitiveLevelExpert
		}
		if member.Level != wantLevel {
			t.Fatalf("level of %d = %q, want %q", member.SessionID, member.Level, wantLevel)
		}
	}
	if want := []int64{direct, nested, successor}; !slices.Equal(launched, want) {
		t.Fatalf("team = %v, want %v", launched, want)
	}
	if !slices.Equal(outside, []int64{lead}) {
		t.Fatalf("outside launchers = %v, want %v", outside, []int64{lead})
	}
}
