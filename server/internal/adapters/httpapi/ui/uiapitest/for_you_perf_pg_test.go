package uiapitest

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/adapters/s3"
	authapp "odea/server/internal/app/auth"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/app/shared"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testui"
)

func TestForYouEndpointQueryCeilingPG17(t *testing.T) {
	pool := testhttp.StartParityPG(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	clk := ports.NewFakeClock(now)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	txMgr := postgres.NewTxManager(pool)
	eph := postgres.NewEphemeralStore(pool, clk)
	secretKeys, err := domain.NewEphemeralSecretKeyRing("v1")
	if err != nil {
		t.Fatalf("secret key ring: %v", err)
	}
	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	gwRepo := postgres.NewGatewayRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	contentRepo := postgres.NewContentRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
	projectsRepo := postgres.NewProjectsRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)
	msgSvc := testmessaging.New(txMgr, msgRepo, authRepo, nil, clk)
	orchSvc := testorchestration.New(txMgr, orchRepo, machRepo, sessRepo, msgSvc, nil, clk)
	orchSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetEphemeralStore(eph)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Version: "test", Clock: clk, Logger: logger, DBReady: true, Ephemeral: eph,
		Auth: authapp.NewService(txMgr, authapp.Stores{
			Users:           authRepo,
			Provisioning:    authRepo,
			Sessions:        authRepo,
			EmailAuth:       authRepo,
			Passkeys:        authRepo,
			PasskeySecurity: authRepo,
			AdminTelemetry:  authRepo,
			Feedback:        authRepo,
			Console:         authRepo,
			AdminRefusals:   authRepo,
			Machines:        machRepo,
			SessionsLookup:  sessRepo,
			Gateways:        gwRepo,
		}, clk),
		Enrollment: machinesapp.NewEnrollmentService(txMgr, authRepo, machinesapp.EnrollmentStores{
			Machines:           machRepo,
			Tokens:             machRepo,
			Lifecycle:          machRepo,
			Enrollments:        machRepo,
			Decisions:          machRepo,
			Codes:              machRepo,
			NameChecks:         machRepo,
			Installed:          machRepo,
			InstallationTokens: machRepo,
		}, clk),
		Machines: machinesapp.NewService(machinesapp.Stores{
			Machines:          machRepo,
			Overview:          machRepo,
			OverviewInventory: machRepo,
			OverviewAccounts:  machRepo,
			RepoApprovals:     machRepo,
			RepoInventory:     machRepo,
			RepoProposals:     machRepo,
			AdminDetails:      machRepo,
		}),
		Sessions:  testhttp.NewTestSessionService(txMgr, sessRepo, eph, clk, "test"),
		Messaging: msgSvc,
		Content:   testhttp.NewTestContentService(txMgr, contentRepo, s3.NewMemoryObjectStore(), clk, secretKeys),
		Launches:  orchSvc,
		Projects:  testhttp.NewTestProjectsService(txMgr, projectsRepo, clk),
		UI:        testui.New(uiRepo, clk, "test"),
	})

	one := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
		return id
	}
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('FY Perf Org', 'active') RETURNING id`)
	owner := one(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at) VALUES ('fy-op', 'FY Op', 'fy-op@example.test', TRUE, 'active', $1) RETURNING id`, now)
	foreignOwner1 := one(`INSERT INTO users (login, display_name, email, state, created_at) VALUES ('fy-f1', 'Foreign One', 'fy-f1@example.test', 'active', $1) RETURNING id`, now)
	foreignOwner2 := one(`INSERT INTO users (login, display_name, email, state, created_at) VALUES ('fy-f2', 'Foreign Two', 'fy-f2@example.test', 'active', $1) RETURNING id`, now)
	mustExec(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member'), ($1, $4, 'member')`, orgID, owner, foreignOwner1, foreignOwner2)

	cookie := "tok-fy-perf-ceiling"
	mustExec(`INSERT INTO ui_sessions (token_hash, user_id, created_at, expires_at) VALUES ($1, $2, $3, $4)`, shared.SHA256Hex(cookie), owner, now, now.Add(24*time.Hour))

	machOwn := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('op-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, owner, now)
	machF1 := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('f1-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, foreignOwner1, now)
	machF2 := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('f2-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, foreignOwner2, now)
	mustExec(`INSERT INTO installations (machine_id, tool, version, capabilities, measured_at) VALUES ($1, 'claude-code', '1.0', '{"models":[{"id":"claude-sonnet-4","context_max":200000}]}'::jsonb, $2)`, machOwn, now)

	humanOwn := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'fy-op', 'human', '', $3, $3) RETURNING id`, machOwn, owner, now)
	agentOwn := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'claude', 'claude-code', 'odea', $2, $2) RETURNING id`, machOwn, now)
	agentF1 := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'helper1', 'claude-code', 'r1', $2, $2) RETURNING id`, machF1, now)
	agentF2 := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'helper2', 'gemini', 'r2', $2, $2) RETURNING id`, machF2, now)

	sessOwn := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'fyp01', 'cli', 'poll', 'claude-sonnet-4', $2, $2) RETURNING id`, agentOwn, now)
	sessF1 := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'f1s01', 'cli', 'poll', 'claude-sonnet-4', $2, $2) RETURNING id`, agentF1, now)
	sessF2 := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'f2s01', 'cli', 'poll', 'gemini-2.5-pro', $2, $2) RETURNING id`, agentF2, now)
	mustExec(`INSERT INTO session_metrics (session_id, context_used, context_max, nature, metric_state, measured_at) VALUES ($1, 50000, 200000, 'fill', 'ok', $2)`, sessOwn, now)
	mustExec(`INSERT INTO actions (type, state, target_session_id, requester_kind, requester_handle, depth, requested_at) VALUES ('odea/session.compact', 'requested', $1, 'human', 'fy-op@odea', 1, $2)`, sessOwn, now)

	team1 := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'T1', $2) RETURNING id`, orgID, now)
	team2 := one(`INSERT INTO teams (organization_id, name, created_at) VALUES ($1, 'T2', $2) RETURNING id`, orgID, now)
	mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $3), ($1, $4), ($2, $3), ($2, $5)`, team1, team2, owner, foreignOwner1, foreignOwner2)
	mustExec(`INSERT INTO availabilities (team_id, agent_id, direction, granted_by, granted_at) VALUES ($1, $3, 'both', $4, $6), ($2, $5, 'both', $4, $6)`, team1, team2, agentF1, foreignOwner1, agentF2, now)

	th1 := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Team Thread 1', $3, 'team', $1, 'open', $2, $2) RETURNING id`, team1, now, humanOwn)
	th2 := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Team Thread 2', $3, 'team', $1, 'open', $2, $2) RETURNING id`, team2, now, humanOwn)
	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $3, NULL, 'member', $5), ($1, $4, $6, 'member', $5), ($2, $3, NULL, 'member', $5)`, th1, th2, humanOwn, agentOwn, now, sessOwn)
	msg1 := one(`INSERT INTO messages (thread_id, team_id, author_agent, author_session, kind, content, created_at) VALUES ($1, $5, $2, $3, 'request', 'Please choose', $4) RETURNING id`, th1, agentF1, sessF1, now, team1)
	msg2 := one(`INSERT INTO messages (thread_id, team_id, author_agent, author_session, kind, content, created_at) VALUES ($1, $5, $2, $3, 'request', 'Also check this', $4) RETURNING id`, th2, agentF2, sessF2, now, team2)
	mustExec(`INSERT INTO request_statuses (message_id, agent_id, received_at, received_mode) VALUES ($1, $3, $4, 'poll'), ($2, $3, $4, 'poll')`, msg1, msg2, humanOwn, now)
	mustExec(`INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, created_at) VALUES ($1, $3, $4, 'join 1', $5), ($2, $6, $7, 'join 2', $5)`, th1, th2, agentF1, sessF1, now, agentF2, sessF2)

	deckID := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, created_at) VALUES ($1, 'Review Deck', 'read', 'human', $2, 'ready', $3) RETURNING id`, th1, agentOwn, now)
	mustExec(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', 'block body', 'to_review', 1, $3, $3, $3, $4, $4)`, deckID, th1, agentOwn, now)

	repo1 := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/fy-op/odea', 'odea', 2, $2, $2) RETURNING id`, owner, now)
	repo2 := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/fy-op/other', 'other', 1, $2, $2) RETURNING id`, owner, now)
	mustExec(`INSERT INTO repository_sheet_versions (repository_id, version, title, author_kind, author_label, created_at) VALUES ($1, 1, 'Odea', 'human', 'fy-op@odea', $2), ($1, 2, 'Odea', 'agent', 'claude@op-box', $2), ($3, 1, 'Other', 'human', 'fy-op@odea', $2)`, repo1, now, repo2)
	mustExec(`INSERT INTO repository_alerts (owner_user_id, repository_id, kind, base_version, new_version, actor_label, reason, created_at) VALUES ($1, $2, 'human_version_modified', 1, 2, 'claude@op-box', 'reason 1', $4), ($1, $3, 'conflicting_edits', 1, NULL, 'claude@op-box', 'reason 2', $4)`, owner, repo1, repo2, now)

	mustExec(`INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_at) VALUES ($1, 'repository', '/srv/waiting', 'detected', $2, 'fy-op@odea', $2)`, machOwn, now)
	if err := eph.UpsertPresence(ctx, ports.SessionPresence{SessionID: sessOwn, LastSeenAt: now, ActivityState: "working", ActivityAt: &now}, 5*time.Minute); err != nil {
		t.Fatalf("upsert presence: %v", err)
	}

	forYou := func() (*httptest.ResponseRecorder, int) {
		reqCtx, counter := dbtrace.WithCounter(ctx)
		req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/for-you", nil).WithContext(reqCtx)
		req.RemoteAddr = "127.0.0.1:12345"
		req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookie})
		req.Header.Set("X-Odea-Interface", "1")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec, int(counter.Count())
	}
	rec, count := forYou()

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/ui/for-you = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if alerts, _ := payload["project_alerts"].([]any); len(alerts) != 2 {
		t.Fatalf("project_alerts = %v, want 2", payload["project_alerts"])
	}
	if qs, _ := payload["questions"].([]any); len(qs) != 2 {
		t.Fatalf("questions = %v, want 2", payload["questions"])
	}
	for _, list := range []string{"documents", "unapproved_repositories", "threads"} {
		if items, _ := payload[list].([]any); len(items) == 0 {
			t.Fatalf("%s is empty: its reads are not measured", list)
		}
	}
	if !strings.Contains(rec.Body.String(), `"has_working_agent":true`) {
		t.Fatal("no thread is worked on: the working state reads are not measured")
	}
	// Round-trip budget for this request: 22 on PostgreSQL 17 for this dataset, with no margin:
	// every new query must be justified (#3146).
	const ceiling = 22
	t.Logf("GET /api/v3/ui/for-you db_round_trips=%d (ceiling=%d)", count, ceiling)
	if count > ceiling {
		t.Fatalf("GET /api/v3/ui/for-you issued %d queries, exceeds ceiling %d", count, ceiling)
	}

	drafted := func() int {
		id := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, created_at) VALUES ($1, 'Drafted', 'decide', 'human', $2, 'ready', $3) RETURNING id`, th1, agentOwn, now)
		mustExec(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', 'block body', 'to_review', 1, $3, $3, $3, $4, $4)`, id, th1, agentOwn, now)
		mustExec(`UPDATE decks SET round = 2, state = 'draft' WHERE id = $1`, id)
		rec, count := forYou()
		if rec.Code != http.StatusOK {
			t.Fatalf("for-you with a draft = %d: %s", rec.Code, rec.Body.String())
		}
		return count
	}
	one1 := drafted()
	drafted()
	if several := drafted(); several != one1 {
		t.Errorf("for-you with one draft = %d queries, with three = %d", one1, several)
	}

	multiRound := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, round, ready_at, created_at) VALUES ($1, 'Multi Round', 'decide', 'human', $2, 'ready', 2, $3, $3) RETURNING id`, th1, agentOwn, now)
	mustExec(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', 'round 2 choice', 'to_review', 2, $3, $3, $3, $4, $4)`, multiRound, th1, agentOwn, now)
	mustExec(`INSERT INTO messages (thread_id, team_id, author_agent, kind, content, event, event_data, created_at) VALUES ($1, $2, $3, 'system', 'feedback sent', 'document', jsonb_build_object('deck', true, 'document_id', $4::bigint, 'round', 1, 'feedback', true), $5)`, th1, team1, humanOwn, multiRound, now)
	recMulti, countMulti := forYou()
	if recMulti.Code != http.StatusOK {
		t.Fatalf("for-you with multi-round deck = %d: %s", recMulti.Code, recMulti.Body.String())
	}
	if !strings.Contains(recMulti.Body.String(), `"Multi Round"`) {
		t.Fatalf("multi-round deck missing from for-you response")
	}

	for i := 0; i < 3; i++ {
		filedID := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, created_at) VALUES ($1, 'Filed Quietly', 'read', 'human', $2, 'ready', $3) RETURNING id`, th1, agentOwn, now)
		blkID := one(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', 'quiet body', 'to_review', 1, $3, $3, $3, $4, $4) RETURNING id`, filedID, th1, agentOwn, now)
		mustExec(`INSERT INTO deck_reads (user_id, deck_id, seen_at, max_block_id, opened_at, filed_at) VALUES ($1, $2, $3, $4, $3, $3)`, owner, filedID, now, blkID)
	}
	recFiled, countFiled := forYou()
	if recFiled.Code != http.StatusOK {
		t.Fatalf("for-you with filed decks = %d: %s", recFiled.Code, recFiled.Body.String())
	}
	if strings.Contains(recFiled.Body.String(), `"Filed Quietly"`) {
		t.Fatalf("filed deck without news must not appear in for-you response")
	}
	if countFiled != countMulti {
		t.Errorf("filed decks without news changed query count: before=%d, after=%d", countMulti, countFiled)
	}

	listDocuments := func() (*httptest.ResponseRecorder, int) {
		reqCtx, counter := dbtrace.WithCounter(ctx)
		req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents?view=all&limit=50", nil).WithContext(reqCtx)
		req.RemoteAddr = "127.0.0.1:12345"
		req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookie})
		req.Header.Set("X-Odea-Interface", "1")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec, int(counter.Count())
	}
	docsRec1, docsCount1 := listDocuments()
	if docsRec1.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/ui/documents = %d, want 200: %s", docsRec1.Code, docsRec1.Body.String())
	}
	const docsCeiling = 14
	t.Logf("GET /api/v3/ui/documents db_round_trips=%d (ceiling=%d)", docsCount1, docsCeiling)
	if docsCount1 > docsCeiling {
		t.Fatalf("GET /api/v3/ui/documents issued %d queries, exceeds ceiling %d", docsCount1, docsCeiling)
	}
	for i := 0; i < 4; i++ {
		extraID := one(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, state, created_at) VALUES ($1, 'Extra Doc', 'decide', 'human', $2, 'ready', $3) RETURNING id`, th1, agentOwn, now)
		mustExec(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at) VALUES ($1, $2, 1, 'text', 'extra body', 'to_review', 1, $3, $3, $3, $4, $4)`, extraID, th1, agentOwn, now)
	}
	docsRec2, docsCount2 := listDocuments()
	if docsRec2.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/ui/documents after seeding = %d: %s", docsRec2.Code, docsRec2.Body.String())
	}
	if docsCount2 != docsCount1 {
		t.Errorf("GET /api/v3/ui/documents query count scaled with deck count: before=%d, after=%d", docsCount1, docsCount2)
	}
}
