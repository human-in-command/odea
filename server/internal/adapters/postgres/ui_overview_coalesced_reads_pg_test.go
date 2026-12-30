package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestUIOverviewCoalescedReadsUseOneStatementAndKeepTheirRows(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Now().UTC().Truncate(time.Second)
	windowStart, recentCutoff := now.Add(-3*time.Hour), now.Add(-10*time.Minute)

	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	viewer := insert(`INSERT INTO users (login, display_name, email, state) VALUES ('reads-viewer', 'Viewer', 'viewer@example.test', 'active') RETURNING id`)
	teammate := insert(`INSERT INTO users (login, display_name, email, state) VALUES ('reads-mate', 'Mate', 'mate@example.test', 'active') RETURNING id`)
	machine := insert(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('reads-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, viewer, now)
	human := insert(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'viewer', 'human', '', $3, $3) RETURNING id`, machine, viewer, now)
	silentBox := insert(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('reads-quiet', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, viewer, now)
	silentHuman := insert(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'viewer', 'human', 'repo', $3, $3) RETURNING id`, silentBox, viewer, now)
	guest := insert(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'visitor', 'guest', '', $2, $2) RETURNING id`, machine, now)

	thread := func(subject string) int64 {
		return insert(`INSERT INTO threads (subject, created_by, state, scope, owner_user_id, created_at, last_activity_at)
		               VALUES ($1, $2, 'open', 'personal', $3, $4, $4) RETURNING id`, subject, human, viewer, now)
	}
	joined, left := thread("joined"), thread("left")
	exec(`INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, joined, human)
	post := func(threadID, author int64, at time.Time) {
		insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		        VALUES ($1, $2, 'message', $3, 'hello', $4) RETURNING id`, threadID, viewer, author, at)
	}
	post(joined, human, now.Add(-time.Hour))
	post(joined, human, now.Add(-time.Minute))
	post(joined, human, now.Add(-5*time.Hour))
	post(left, human, now.Add(-time.Hour))
	post(joined, guest, now.Add(-time.Minute))
	post(joined, guest, now.Add(-2*time.Hour))
	insert(`INSERT INTO gateways (thread_id, name, agent_id, salt, code_hash, token_hash, created_by, created_at, expires_at, activated_at)
	        VALUES ($1, 'visitor', $2, 'salt', 'code-hash', 'token-hash', 'viewer', $3, $4, $3) RETURNING id`, joined, guest, now, now.Add(time.Hour))

	org := insert(`INSERT INTO organizations (name, created_at) VALUES ('org-reads', $1) RETURNING id`, now)
	team := insert(`INSERT INTO teams (organization_id, name, is_default) VALUES ($1, 'Reads Team', FALSE) RETURNING id`, org)
	exec(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, org, viewer, teammate)
	exec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, team, viewer, teammate)

	account := insert(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'anthropic', 'main', 'subscription', 'reads-key') RETURNING id`, viewer)
	bare := insert(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'openai', 'other', 'subscription', 'bare-key') RETURNING id`, viewer)
	expiresAt := now.Add(24 * time.Hour)
	weekly := insert(`INSERT INTO tool_account_allowances (tool_account_id, quota_key, kind, payer, measure_origin, remaining_amount, currency, expires_at)
	                  VALUES ($1, 'weekly', 'credit', 'paid', 'read', 12.5, 'EUR', $2) RETURNING id`, account, expiresAt)
	plan := insert(`INSERT INTO tool_account_allowances (tool_account_id, quota_key, kind, payer, measure_origin)
	                VALUES ($1, 'fast', 'plan', 'free', 'declared') RETURNING id`, account)

	repo := postgres.NewUIRepo(pool)
	counted := func(read func(context.Context) error) {
		t.Helper()
		countedCtx, counter := dbtrace.WithCounter(ctx)
		if err := read(countedCtx); err != nil {
			t.Fatal(err)
		}
		if counter.Count() != 1 {
			t.Fatalf("statements = %d, want 1", counter.Count())
		}
	}

	var humans []uiports.UIOverviewHumanRow
	counted(func(c context.Context) (err error) {
		humans, err = repo.ListOverviewHumans(c, viewer, windowStart, recentCutoff)
		return err
	})
	if len(humans) != 2 || humans[0].AgentID != human || humans[1].AgentID != silentHuman {
		t.Fatalf("humans = %+v", humans)
	}
	wantThreads := []uiports.UIOverviewHumanThreadRow{
		{ThreadID: joined, Count: 2, Recent: 1, Member: true},
		{ThreadID: left, Count: 1},
	}
	if !reflect.DeepEqual(humans[0].Threads, wantThreads) || len(humans[1].Threads) != 0 {
		t.Fatalf("human threads = %+v / %+v", humans[0].Threads, humans[1].Threads)
	}
	if humans[0].Repo != "aucun" || humans[0].Machine != "reads-box" || !humans[0].LastSeen.Equal(now) {
		t.Fatalf("human = %+v", humans[0])
	}

	var guests []uiports.UIOverviewGuestRow
	counted(func(c context.Context) (err error) {
		guests, err = repo.ListOverviewActiveGuests(c, viewer, windowStart, recentCutoff)
		return err
	})
	if len(guests) != 1 || guests[0].AgentID != guest || guests[0].ThreadID != joined || guests[0].Messages != 2 || guests[0].Recent != 1 {
		t.Fatalf("guests = %+v", guests)
	}

	var roster uiports.UIOverviewTeamRoster
	counted(func(c context.Context) (err error) {
		roster, err = repo.LoadOverviewTeamRoster(c, []int64{team}, []int64{org})
		return err
	})
	wantRoster := uiports.UIOverviewTeamRoster{
		Members: []uiports.UIOverviewTeamMemberRow{
			{TeamID: team, UserID: teammate, DisplayName: "Mate"},
			{TeamID: team, UserID: viewer, DisplayName: "Viewer", HasMachine: true},
		},
		Orgs: []uiports.UIOverviewOrgCountRow{{ID: org, Name: "org-reads", MemberCount: 2, TeamCount: 1}},
	}
	if !reflect.DeepEqual(roster, wantRoster) {
		t.Fatalf("roster = %+v, want %+v", roster, wantRoster)
	}

	var accounts []uiports.UIQuotaAccountRow
	counted(func(c context.Context) (err error) {
		accounts, err = repo.ListUIQuotaAccounts(c, viewer)
		return err
	})
	if len(accounts) != 2 || accounts[0].ID != account || accounts[1].ID != bare || len(accounts[1].Allowances) != 0 {
		t.Fatalf("accounts = %+v", accounts)
	}
	got := accounts[0].Allowances
	if len(got) != 2 || got[1].ExpiresAt == nil || !got[1].ExpiresAt.Equal(expiresAt) {
		t.Fatalf("allowances = %+v", got)
	}
	got[1].ExpiresAt = &expiresAt
	amount := 12.5
	wantAllowances := []domain.SubscriptionAllowance{
		{ID: plan, ToolAccountID: account, QuotaKey: "fast", Kind: domain.AllowanceKind("plan"), Payer: domain.AllowancePayer("free"), MeasureOrigin: domain.AllowanceMeasureOrigin("declared")},
		{ID: weekly, ToolAccountID: account, QuotaKey: "weekly", Kind: domain.AllowanceKind("credit"), Payer: domain.AllowancePayer("paid"), MeasureOrigin: domain.AllowanceMeasureOrigin("read"), RemainingAmount: &amount, Currency: "EUR", ExpiresAt: &expiresAt},
	}
	if !reflect.DeepEqual(got, wantAllowances) {
		t.Fatalf("allowances = %+v, want %+v", got, wantAllowances)
	}
}
