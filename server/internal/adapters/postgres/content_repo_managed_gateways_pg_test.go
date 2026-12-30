package postgres_test

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestListManagedGatewaysShowsOnlyThreadsTheUserMayManage(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	run := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	user := func(login string) int64 {
		return seedID(`INSERT INTO users (login, display_name, email, state) VALUES ($1, $1, $2, 'active') RETURNING id`, login, login+"@example.test")
	}
	reader, other, orgGuest := user("acc-reader"), user("acc-other"), user("acc-guest")
	machine := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('acc-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, other, now)
	author := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'acc-agent', 'claude-code', 'repo-acc', $2, $2) RETURNING id`, machine, now)

	org := seedID(`INSERT INTO organizations (name) VALUES ('acc-org') RETURNING id`)
	team := seedID(`INSERT INTO teams (organization_id, name) VALUES ($1, 'acc-team') RETURNING id`, org)
	for member, role := range map[int64]string{reader: "member", orgGuest: "guest"} {
		run(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, $3)`, org, member, role)
		run(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, team, member)
	}

	personal := func(subject string, owner int64) int64 {
		return seedID(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ($1, $2, 'personal', $3) RETURNING id`, subject, author, owner)
	}
	teamThread := func(subject, visibility string) int64 {
		return seedID(`INSERT INTO threads (subject, created_by, scope, team_id, team_visibility) VALUES ($1, $2, 'team', $3, $4) RETURNING id`, subject, author, team, visibility)
	}
	own := personal("Own thread", reader)
	foreign := personal("Foreign thread", other)
	shared := teamThread("Team thread", "team")
	closed := teamThread("Participants only", "participants")
	joined := teamThread("Participants with the guest", "participants")

	guestHuman := seedID(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo) VALUES ($1, $2, 'acc-person', 'human', '') RETURNING id`, machine, orgGuest)
	run(`INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, joined, guestHuman)

	for i, thread := range []int64{own, foreign, shared, closed, joined} {
		run(`INSERT INTO gateways (thread_id, name, agent_id, salt, code_hash, token_hash, created_by, expires_at, permissions)
			VALUES ($1, 'Visitor', $2, 'salt', $3, $4, 'acc-other', $5, 'read_only')`,
			thread, author, "code-"+strconv.Itoa(i), "token-"+strconv.Itoa(i), now.Add(24*time.Hour))
	}

	repo := postgres.NewContentRepo(pool)
	for _, tc := range []struct {
		name string
		user int64
		want []int64
	}{
		{"team member", reader, []int64{own, shared}},
		{"owner of another personal thread", other, []int64{foreign}},
		{"organization guest", orgGuest, []int64{joined}},
	} {
		gateways, err := repo.ListManagedGateways(ctx, tc.user)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := make([]int64, 0, len(gateways))
		for _, gateway := range gateways {
			got = append(got, gateway.ThreadID)
			if gateway.Salt != "" || gateway.CodeHash != "" || gateway.TokenHash != nil {
				t.Fatalf("%s: a secret was read with gateway %d", tc.name, gateway.ID)
			}
			if gateway.ThreadSubject == "" || gateway.Permissions != "read_only" {
				t.Fatalf("%s: gateway %+v", tc.name, gateway)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Fatalf("%s: threads = %v, want %v", tc.name, got, tc.want)
		}
		for _, thread := range []int64{own, foreign, shared, closed, joined} {
			member, err := repo.IsUserThreadMember(ctx, thread, tc.user)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if member != slices.Contains(tc.want, thread) {
				t.Fatalf("%s: member of thread %d = %v", tc.name, thread, member)
			}
		}
	}
}
