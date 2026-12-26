package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/reqcache"
	"odea/server/internal/testpg"
)

// TestUIRepoLoadProjectIndexSharesReqcacheWithPublicNames verifies that
// UIRepo.LoadProjectIndex and MessagingRepo.ResolvePublicAgentNames share
// reqcache.WithProjectIndexes, preserve space metadata, return identical
// resolutions to uncached runs, and load each owner's 4-query index at most once.
func TestUIRepoLoadProjectIndexSharesReqcacheWithPublicNames(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userA := one(`INSERT INTO users (login, display_name, email, state) VALUES ('idx-a', 'Idx A', 'idx-a@example.test', 'active') RETURNING id`)
	userB := one(`INSERT INTO users (login, display_name, email, state) VALUES ('idx-b', 'Idx B', 'idx-b@example.test', 'active') RETURNING id`)
	machA := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('box-a', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userA, now)
	machB := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('box-b', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userB, now)
	agentA := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'a1', 'claude-code', 'alpha', $2, $2) RETURNING id`, machA, now)
	agentB := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'b1', 'gemini', 'beta', $2, $2) RETURNING id`, machB, now)

	spaceWork := one(`INSERT INTO spaces (owner_user_id, key, label, is_default, created_at) VALUES ($1, 'work', 'Work', TRUE, $2) RETURNING id`, userA, now)
	repoA := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces, created_at, updated_at) VALUES ($1, 'git.example.test/idx-a/alpha', 'alpha', FALSE, $2, $2) RETURNING id`, userA, now)
	if _, err := pool.Exec(ctx, `INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2)`, repoA, spaceWork); err != nil {
		t.Fatalf("seed repository_spaces: %v", err)
	}
	repoB := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces, created_at, updated_at) VALUES ($1, 'git.example.test/idx-b/beta', 'beta', TRUE, $2, $2) RETURNING id`, userB, now)
	_ = repoB

	uiRepo := postgres.NewUIRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)

	type runResult struct {
		names1   map[int64]domain.PublicAgentName
		names2   map[int64]domain.PublicAgentName
		spacesA  []string
		allA     bool
		allB     bool
		resolved bool
	}
	run := func(c context.Context) (runResult, int64) {
		c, counter := dbtrace.WithCounter(c)
		names1 := msgRepo.ResolvePublicAgentNames(c, []int64{agentA, agentB}, nil)
		idxA1, errA1 := uiRepo.LoadProjectIndex(c, userA)
		idxA2, errA2 := uiRepo.LoadProjectIndex(c, userA)
		_, errB0 := uiRepo.LoadProjectIndex(c, userB)
		idxB, errB := uiRepo.LoadProjectIndex(c, userB)
		if err := errors.Join(errA1, errA2, errB0, errB); err != nil {
			t.Fatalf("load project index: %v", err)
		}
		names2 := msgRepo.ResolvePublicAgentNames(c, []int64{agentA}, nil)
		pA1, okA1 := idxA1.Resolve(domain.SessionProjectInput{AgentRepo: "alpha", MachineID: machA})
		pA2, _ := idxA2.Resolve(domain.SessionProjectInput{AgentRepo: "alpha", MachineID: machA})
		pB, _ := idxB.Resolve(domain.SessionProjectInput{AgentRepo: "beta", MachineID: machB})
		if !reflect.DeepEqual(pA1, pA2) {
			t.Fatalf("repeated LoadProjectIndex differed: %+v vs %+v", pA1, pA2)
		}
		return runResult{
			names1:   names1,
			names2:   names2,
			spacesA:  pA1.Spaces,
			allA:     pA1.AllSpaces,
			allB:     pB.AllSpaces,
			resolved: okA1,
		}, counter.Count()
	}

	plain, plainQueries := run(ctx)
	cached, cachedQueries := run(reqcache.WithProjectIndexes(ctx))

	if !reflect.DeepEqual(plain, cached) {
		t.Fatalf("cached results differ\n plain:  %+v\n cached: %+v", plain, cached)
	}
	if !cached.resolved || len(cached.spacesA) != 1 || cached.spacesA[0] != "work" || cached.allA || !cached.allB {
		t.Fatalf("expected space metadata preserved under reqcache, got %+v", cached)
	}
	// 2 ResolvePublicAgentNames seed lookups + 2 owners * 4 project-index queries = 10 max.
	if want := int64(2 + 2*4); cachedQueries > want {
		t.Fatalf("cached run issued %d queries, want at most %d (uncached: %d)", cachedQueries, want, plainQueries)
	}
	if cachedQueries >= plainQueries {
		t.Fatalf("cache saved nothing: %d cached vs %d plain queries", cachedQueries, plainQueries)
	}
}

// TestForYouBatchedQueriesParityAndCeiling verifies query ceilings and scope parity
// for ForYouAlerts, ListAgentAvailabilityRefsByTeams, LoadDeckNewsBulk, and For You queries.
func TestForYouBatchedQueriesParityAndCeiling(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('Perf Org', 'active') RETURNING id`)
	owner := one(`INSERT INTO users (login, display_name, email, state) VALUES ('fy-owner', 'FY Owner', 'fy-owner@example.test', 'active') RETURNING id`)
	other := one(`INSERT INTO users (login, display_name, email, state) VALUES ('fy-other', 'FY Other', 'fy-other@example.test', 'active') RETURNING id`)
	mustExec(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, orgID, owner, other)

	machOwner := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('fy-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, owner, now)
	machOther := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('other-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, other, now)
	humanOwner := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'fy-owner', 'human', '', $3, $3) RETURNING id`, machOwner, owner, now)
	foreign1 := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'f1', 'claude-code', 'r1', $2, $2) RETURNING id`, machOther, now)
	foreign2 := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'f2', 'gemini', 'r2', $2, $2) RETURNING id`, machOther, now)
	ownerAgent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'own-agent', 'codex', 'r1', $2, $2) RETURNING id`, machOwner, now)

	// 1. Batched ForYouAlerts: 2 unmerged owner repos + 1 merged owner repo + 1 other-owner repo.
	repo1 := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'k/r1', 'Repo One', 2, $2, $2) RETURNING id`, owner, now)
	repo2 := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'k/r2', 'Repo Two', 1, $2, $2) RETURNING id`, owner, now)
	repoMerged := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, merged_into_id, current_version, created_at, updated_at) VALUES ($1, 'k/rm', 'Repo Merged', $2, 1, $3, $3) RETURNING id`, owner, repo1, now)
	repoOther := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'k/ro', 'Repo Other', 1, $2, $2) RETURNING id`, other, now)

	mustExec(`INSERT INTO repository_sheet_versions (repository_id, version, title, author_kind, author_label, created_at) VALUES
		($1, 1, 'R1', 'human', 'fy-owner@odea', $2),
		($1, 2, 'R1', 'agent', 'agent@fy-box', $2),
		($3, 1, 'R2', 'human', 'editor@odea', $2)
	`, repo1, now, repo2)
	mustExec(`INSERT INTO repository_alerts (owner_user_id, repository_id, kind, base_version, new_version, actor_label, reason, created_at) VALUES
		($1, $2, 'human_version_modified', 1, 2, 'agent@fy-box', 'edit 1', $6),
		($1, $3, 'conflicting_edits', 1, NULL, 'other@fy-box', 'edit 2', $7),
		($1, $4, 'human_version_modified', NULL, NULL, 'old', 'merged should hide', $7),
		($5, $8, 'human_version_modified', NULL, NULL, 'other', 'other owner should hide', $7)
	`, owner, repo1, repo2, repoMerged, other, now.Add(-2*time.Minute), now.Add(-time.Minute), repoOther)

	projRepo := postgres.NewProjectsRepo(pool)
	projSvc := projectsapp.NewService(postgres.NewTxManager(pool), projectsapp.Stores{
		Projects:          projRepo,
		ProjectMarks:      projRepo,
		Repositories:      projRepo,
		RepositoryLookups: projRepo,
		RepositoryKeys:    projRepo,
		Sheets:            projRepo,
		ThreadSheets:      projRepo,
		Presence:          projRepo,
		PresenceActivity:  projRepo,
		Drifts:            projRepo,
		Alerts:            projRepo,
		AlertResolution:   projRepo,
		Governance:        projRepo,
		Services:          projRepo,
		ServiceAudiences:  projRepo,
		Spaces:            projRepo,
		SpaceMutations:    projRepo,
		Views:             projRepo,
		ViewLookups:       projRepo,
	}, ports.NewFakeClock(now))
	alertCtx, alertCounter := dbtrace.WithCounter(ctx)
	alerts, err := projSvc.ForYouAlerts(alertCtx, owner)
	if err != nil {
		t.Fatalf("ForYouAlerts: %v", err)
	}
	if len(alerts) != 2 {
		t.Fatalf("ForYouAlerts len = %d, want 2 (merged & other owner excluded): %+v", len(alerts), alerts)
	}
	if alerts[0].Alert.RepositoryID != repo2 || alerts[0].RepositoryKey != "k/r2" || alerts[0].BaseAuthor == nil || *alerts[0].BaseAuthor != "editor@odea" || alerts[0].NewAuthor != nil {
		t.Fatalf("unexpected alert[0]: %+v", alerts[0])
	}
	if alerts[1].Alert.RepositoryID != repo1 || alerts[1].RepositoryKey != "k/r1" || alerts[1].BaseAuthor == nil || *alerts[1].BaseAuthor != "fy-owner@odea" || alerts[1].NewAuthor == nil || *alerts[1].NewAuthor != "agent@fy-box" {
		t.Fatalf("unexpected alert[1]: %+v", alerts[1])
	}
	if alertCounter.Count() > 2 {
		t.Fatalf("ForYouAlerts issued %d queries, want at most 2", alertCounter.Count())
	}

	// 2. Batched ListAgentAvailabilityRefsByTeams across 2 teams.
	team1 := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'Team One', $2) RETURNING id`, orgID, now)
	team2 := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'Team Two', $2) RETURNING id`, orgID, now)
	mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $3), ($1, $4), ($2, $3), ($2, $4)`, team1, team2, owner, other)
	av1 := one(`INSERT INTO availabilities (team_id, agent_id, direction, granted_by, granted_at) VALUES ($1, $2, 'both', $3, $4) RETURNING id`, team1, foreign1, other, now)
	av2 := one(`INSERT INTO availabilities (team_id, agent_id, direction, granted_by, granted_at) VALUES ($1, $2, 'both', $3, $4) RETURNING id`, team2, foreign2, other, now)

	uiRepo := postgres.NewUIRepo(pool)
	avCtx, avCounter := dbtrace.WithCounter(ctx)
	byTeam := uiRepo.ListAgentAvailabilityRefsByTeams(avCtx, []int64{team1, team2}, []int64{foreign1, foreign2}, now)
	if avCounter.Count() != 1 {
		t.Fatalf("ListAgentAvailabilityRefsByTeams issued %d queries, want 1", avCounter.Count())
	}
	if byTeam[team1][foreign1] != "dispo:"+itoa64(av1) || byTeam[team2][foreign2] != "dispo:"+itoa64(av2) || byTeam[team1][foreign2] != "" {
		t.Fatalf("unexpected batched availability refs: %+v", byTeam)
	}

	// 3. Consolidated LoadDeckNewsBulk (1 query instead of 3).
	thOwn := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, created_at, last_activity_at) VALUES ('Own Thread', $3, 'personal', $1, 'open', $2, $2) RETURNING id`, owner, now, ownerAgent)
	thOther := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, created_at, last_activity_at) VALUES ('Other Thread', $3, 'personal', $1, 'open', $2, $2) RETURNING id`, other, now, foreign1)
	deckID := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, created_at) VALUES ($1, 'Deck 1', 'read', 'human', $2, 'ready', $3) RETURNING id`, thOwn, ownerAgent, now)
	blk1 := one(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', 'hi', 'to_review', 1, $3, $3, $3, $4, $4) RETURNING id`, deckID, thOwn, ownerAgent, now)
	blkSelf := one(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 2, 'text', 'mine', 'to_review', 1, $3, $3, $3, $4, $4) RETURNING id`, deckID, thOwn, humanOwner, now)
	_ = blkSelf
	mustExec(`INSERT INTO block_versions (block_id, version, operation, content, position, by_agent, at) VALUES ($1, 2, 'edit', 'hi2', 1, $2, $3)`, blk1, ownerAgent, now)
	mustExec(`INSERT INTO block_remarks (block_id, deck_id, thread_id, body, by_agent, at) VALUES ($1, $2, $3, 'note', $4, $5), ($1, $2, $3, 'mine', $6, $5)`, blk1, deckID, thOwn, ownerAgent, now, humanOwner)

	contentRepo := postgres.NewContentRepo(pool)
	contentSvc := contentapp.NewService(postgres.NewTxManager(pool), contentapp.Stores{UIDocReads: contentRepo}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
	newsCtx, newsCounter := dbtrace.WithCounter(ctx)
	news, err := contentSvc.LoadDeckNewsBulk(newsCtx, owner, []int64{deckID}, map[int64]struct{}{humanOwner: {}})
	if err != nil {
		t.Fatalf("LoadDeckNewsBulk: %v", err)
	}
	if newsCounter.Count() != 1 {
		t.Fatalf("LoadDeckNewsBulk issued %d queries, want 1", newsCounter.Count())
	}
	if got := news[deckID]; got.Added != 1 || got.Modified != 0 || got.Replies != 1 || got.Remarks != 0 {
		t.Fatalf("unexpected deck news: %+v", got)
	}

	// 4. Consolidated ListForYouSections (1 query for simple sections + join requests + open permissions).
	mustExec(`INSERT INTO tool_connections (machine_id, tool, state, reconnect, reason, updated_at) VALUES ($1, 'claude-code', 'disconnected', TRUE, 'auth', $2), ($3, 'gemini', 'disconnected', TRUE, 'other', $2)`, machOwner, now, machOther)
	mustExec(`INSERT INTO pending_agent_invites (thread_id, team_id, target_agent_id, owner_user_id, requester_handle, reason, state, created_at) VALUES ($1, $2, $3, $4, 'other@box', 'help', 'pending', $5), ($6, $2, $7, $8, 'x@box', 'other', 'pending', $5)`, thOwn, team1, ownerAgent, owner, now, thOther, foreign1, other)
	mustExec(`INSERT INTO gateway_proposals (thread_id, name, duration_h, include_history, requester_handle, state, action, permissions, created_at) VALUES ($1, 'gw-own', 24, TRUE, 'own@box', 'pending', 'create', 'read_write', $2), ($3, 'gw-other', 24, TRUE, 'other@box', 'pending', 'create', 'read_write', $2)`, thOwn, now, thOther)
	mustExec(`INSERT INTO ui_logins (user_id, at, ok, ip, origin, browser, new_ip, method) VALUES ($1, $3, TRUE, '192.0.2.10', 'lan', 'Firefox', TRUE, 'code'), ($2, $3, TRUE, '192.0.2.11', 'lan', 'Firefox', TRUE, 'code')`, owner, other, now)
	mustExec(`INSERT INTO ui_factor_alerts (user_id, at, action, kind, label, ip, origin, browser) VALUES ($1, $3, 'added', 'passkey', 'Key A', '192.0.2.10', 'lan', 'Firefox'), ($2, $3, 'added', 'passkey', 'Key B', '192.0.2.11', 'lan', 'Firefox')`, owner, other, now)

	sessOwn := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'fyow1', 'codex', 'push', $2, $2) RETURNING id`, ownerAgent, now)
	sessOther := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'fyot1', 'claude', 'push', $2, $2) RETURNING id`, foreign1, now)
	mustExec(`INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, created_at) VALUES ($1, $2, $3, 'Need access', $4)`, thOwn, ownerAgent, sessOwn, now)
	mustExec(`INSERT INTO permission_requests (request_id, machine_id, session_id, kind, tool, state, since, expires_on, created_at) VALUES ('perm-own', $1, $2, 'tool', 'bash', 'open', $3, $4, $3), ('perm-other', $5, $6, 'tool', 'bash', 'open', $3, $4, $3)`, machOwner, sessOwn, now, now.Add(time.Hour), machOther, sessOther)

	secCtx, secCounter := dbtrace.WithCounter(ctx)
	sections, err := uiRepo.ListForYouSections(secCtx, owner, now.Add(-48*time.Hour), now)
	if err != nil {
		t.Fatalf("ListForYouSections: %v", err)
	}
	if secCounter.Count() != 1 {
		t.Fatalf("ListForYouSections issued %d queries, want 1", secCounter.Count())
	}
	if len(sections.Disconnections) != 1 || sections.Disconnections[0].MachineID != machOwner ||
		len(sections.PendingInvites) != 1 || sections.PendingInvites[0].ThreadID != thOwn ||
		len(sections.GatewayProposal) != 1 || sections.GatewayProposal[0].Name != "gw-own" ||
		len(sections.NewLogins) != 1 || sections.NewLogins[0].IP != "192.0.2.10" ||
		len(sections.FactorChanges) != 1 || sections.FactorChanges[0].Label != "Key A" ||
		len(sections.JoinRequests) != 1 || sections.JoinRequests[0].ThreadID != thOwn ||
		len(sections.OpenPermissions) != 1 || sections.OpenPermissions[0].RequestID != "perm-own" {
		t.Fatalf("unexpected sections or leaked other-user item: %+v", sections)
	}

	// 5. Consolidated ListForYouSessionCards (1 query instead of 2).
	mustExec(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, requested_at) VALUES ($1, $2, 'operator', 'fy-owner@odea', 1, 'requested', $3)`, domain.ActionTypeSessionCompact, sessOwn, now)
	mustExec(`INSERT INTO session_metrics (session_id, context_used, context_max, measured_at) VALUES ($1, 42000, 100000, $2)`, sessOwn, now)

	scCtx, scCounter := dbtrace.WithCounter(ctx)
	sessionCards, err := uiRepo.ListForYouSessionCards(scCtx, owner)
	if err != nil {
		t.Fatalf("ListForYouSessionCards: %v", err)
	}
	if scCounter.Count() != 1 {
		t.Fatalf("ListForYouSessionCards issued %d queries, want 1", scCounter.Count())
	}
	if len(sessionCards.Compactions) != 1 || sessionCards.Compactions[0].SessionID != sessOwn ||
		len(sessionCards.ContextSessions) != 1 || sessionCards.ContextSessions[0].SessionID != sessOwn {
		t.Fatalf("unexpected session cards: %+v", sessionCards)
	}

	// 6. Consolidated ListForYouOpenThreadCards (1 query instead of 4 when no attachment reply).
	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, role, joined_at) VALUES ($1, $2, 'member', $3), ($1, $4, 'member', $3)`, thOwn, humanOwner, now, ownerAgent)
	mustExec(`INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, set_at, state) VALUES ($1, 1, 'Check status', $2, $3, $2, $4, $5, 'active')`, thOwn, now.Add(time.Hour), now.Add(2*time.Hour), humanOwner, now)
	msgOwn := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'message', $3, $4, 'Agent reply', $5) RETURNING id`, thOwn, owner, ownerAgent, sessOwn, now)
	mustExec(`UPDATE threads SET last_message_id = $2 WHERE id = $1`, thOwn, msgOwn)

	tcCtx, tcCounter := dbtrace.WithCounter(ctx)
	threadCards, err := uiRepo.ListForYouOpenThreadCards(tcCtx, owner)
	if err != nil {
		t.Fatalf("ListForYouOpenThreadCards: %v", err)
	}
	if tcCounter.Count() != 1 {
		t.Fatalf("ListForYouOpenThreadCards issued %d queries, want 1", tcCounter.Count())
	}
	if len(threadCards.Threads) != 1 || threadCards.Threads[0].ID != thOwn ||
		threadCards.NextWakeups[thOwn].Body != "Check status" ||
		len(threadCards.LastVisible) != 1 || threadCards.LastVisible[0].MessageID != msgOwn ||
		len(threadCards.Excerpts) != 1 || threadCards.Excerpts[0].MessageID != msgOwn {
		t.Fatalf("unexpected open thread cards: %+v", threadCards)
	}

	// 7. Consolidated GetForYouWithoutAlerts (1 query for established user without foreign requests).
	reqMsg := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, options, created_at) VALUES ($1, $2, 'request', $3, $4, 'Approve?', '["Yes","No"]'::jsonb, $5) RETURNING id`, thOwn, owner, ownerAgent, sessOwn, now)
	mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, reqMsg, humanOwner)
	mustExec(`INSERT INTO enrollments (owner_user_id, device_code_hash, user_code, machine_name, kind, state, requested_at, expires_at, requested_ip, interval_seconds) VALUES ($1, 'hash-1', 'ABC123', 'new-box', 'machine', 'pending', $2, $3, '192.0.2.20', 5)`, owner, now, now.Add(time.Hour))
	mustExec(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, reason, requested_at, abandoned_at) VALUES ($1, $2, 'abandoned', 'operator', 'fy-owner@odea', $3, 'timeout', $4, $4)`, sessOwn, ownerAgent, owner, now)

	fyCtx, fyCounter := dbtrace.WithCounter(ctx)
	fyData, err := uiRepo.GetForYouWithoutAlerts(fyCtx, owner, true, now)
	if err != nil {
		t.Fatalf("GetForYouWithoutAlerts: %v", err)
	}
	if fyCounter.Count() != 1 {
		t.Fatalf("GetForYouWithoutAlerts issued %d queries, want 1", fyCounter.Count())
	}
	if fyData.Guide != nil || len(fyData.PendingRequests) != 1 || fyData.PendingRequests[0].MessageID != reqMsg ||
		len(fyData.PendingEnrollments) != 1 || len(fyData.UnseenHandoffs) != 1 {
		t.Fatalf("unexpected GetForYouWithoutAlerts data: %+v", fyData)
	}
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
