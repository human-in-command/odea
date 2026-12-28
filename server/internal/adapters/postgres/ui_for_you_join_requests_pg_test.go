package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestForYouJoinRequestRowsCarryViewerStanding(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Now().UTC()
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed exec: %v\n%s", err, query)
		}
	}

	org := insert(`INSERT INTO organizations (name) VALUES ('fyj-org') RETURNING id`)
	team := insert(`INSERT INTO teams (organization_id, name) VALUES ($1, 'fyj-team') RETURNING id`, org)
	user := func(login, role string) int64 {
		id := insert(`INSERT INTO users (login, display_name, email) VALUES ($1, $1, $1 || '@example.test') RETURNING id`, login)
		exec(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, $3)`, org, id, role)
		exec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, team, id)
		return id
	}
	member, guest, outsider := user("fyj-member", "member"), user("fyj-guest", "guest"), user("fyj-outsider", "member")
	machine := insert(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'fyj-box', 'machine') RETURNING id`, member)
	agent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'codex', 'fyj-dev', 'demo') RETURNING id`, machine)
	session := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'fyj01', 'codex', 'push') RETURNING id`, agent)
	human := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'fyj-guest', 'demo', $2) RETURNING id`, machine, guest)
	thread := func(visibility string) int64 {
		id := insert(`INSERT INTO threads (subject, created_by, scope, team_id, team_visibility)
			VALUES ('Join request thread', $1, 'team', $2, $3) RETURNING id`, agent, team, visibility)
		exec(`INSERT INTO entry_requests (thread_id, agent_id, session_id, reason) VALUES ($1, $2, $3, 'let me in')`, id, agent, session)
		return id
	}
	open := thread("team")
	restricted := thread("participants")
	exec(`INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, restricted, human)

	repo := postgres.NewUIRepo(pool)
	standing := func(viewer int64) map[int64]bool {
		t.Helper()
		sections, err := repo.ListForYouSections(ctx, viewer, now.Add(-time.Hour), now)
		if err != nil {
			t.Fatalf("ListForYouSections: %v", err)
		}
		out := map[int64]bool{}
		for _, row := range sections.JoinRequests {
			out[row.ThreadID] = row.ViewerIsTeamMember
		}
		return out
	}

	if got := standing(member); len(got) != 1 || !got[open] {
		t.Fatalf("member rows = %v", got)
	}
	if got := standing(outsider); len(got) != 1 || !got[open] {
		t.Fatalf("member outside the restricted thread = %v", got)
	}
	if got := standing(guest); len(got) != 1 || got[restricted] {
		t.Fatalf("guest rows = %v", got)
	}
}
