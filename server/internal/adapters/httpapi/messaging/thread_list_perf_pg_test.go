package messaging_test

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

// TestListThreadsEndpointQueryCeilingPG17 verifies GET /api/v3/threads payload parity and query ceilings (#2655).
func TestListThreadsEndpointQueryCeilingPG17(t *testing.T) {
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

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('List Perf Org', 'active') RETURNING id`)
	owner := one(`INSERT INTO users (login, display_name, email, state, created_at) VALUES ('lp-owner', 'LP Owner', 'lp-owner@example.test', 'active', $1) RETURNING id`, now)
	foreign := one(`INSERT INTO users (login, display_name, email, state, created_at) VALUES ('lp-partner', 'LP Partner', 'lp-partner@example.test', 'active', $1) RETURNING id`, now)
	mustExec(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, orgID, owner, foreign)

	cookie := "tok-list-threads-perf-ceiling"
	mustExec(`INSERT INTO ui_sessions (token_hash, user_id, created_at, expires_at) VALUES ($1, $2, $3, $4)`, shared.SHA256Hex(cookie), owner, now, now.Add(24*time.Hour))

	machOwn := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('host-own', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, owner, now)
	machFor := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('secret-host', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, foreign, now)

	humanOwn := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'lp-owner', 'human', '', $3, $3) RETURNING id`, machOwn, owner, now)
	agentOwn := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'worker-own', 'claude-code', 'app', $2, $2) RETURNING id`, machOwn, now)
	agentFor := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'worker-for', 'gemini', 'lib', $2, $2) RETURNING id`, machFor, now)

	sessOwn := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'lpw01', 'cli', 'poll', 'claude-sonnet-4', $2, $2) RETURNING id`, agentOwn, now)
	sessFor := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'lpf01', 'cli', 'poll', 'gemini-2.5-pro', $2, $2) RETURNING id`, agentFor, now)
	inTurn := true
	if err := eph.UpsertPresence(ctx, ports.SessionPresence{
		SessionID:     sessOwn,
		LastSeenAt:    now,
		InTurn:        &inTurn,
		Presence:      "busy",
		PresenceAt:    &now,
		ActivityAt:    &now,
		ActivityState: "working",
	}, time.Minute); err != nil {
		t.Fatalf("set presence: %v", err)
	}

	spaceWork := one(`INSERT INTO spaces (owner_user_id, key, label, is_default, created_at) VALUES ($1, 'work', 'Work', TRUE, $2) RETURNING id`, owner, now)
	spacePers := one(`INSERT INTO spaces (owner_user_id, key, label, is_default, created_at) VALUES ($1, 'personal', 'Personal', FALSE, $2) RETURNING id`, owner, now)
	repoWork := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/lp/work', 'work-app', 1, $2, $2) RETURNING id`, owner, now)
	repoPers := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/lp/pers', 'pers-app', 1, $2, $2) RETURNING id`, owner, now)
	mustExec(`INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2), ($3, $4)`, repoWork, spaceWork, repoPers, spacePers)
	mustExec(`UPDATE sessions SET repository_id = $2 WHERE id = $1`, sessOwn, repoWork)

	agentPers := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'worker-pers', 'codex', 'pers-app', $2, $2) RETURNING id`, machOwn, now)
	sessPers := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, repository_id, started_at, ended_at, end_reason, last_seen_at) VALUES ($1, 'lpp01', 'cli', 'poll', 'gpt-5', $2, $3, $3, 'detached', $3) RETURNING id`, agentPers, repoPers, now)

	team1 := one(`INSERT INTO teams (organization_id, name, context_tags, created_at) VALUES ($1, 'Team Alpha', ARRAY['work'], $2) RETURNING id`, orgID, now)
	mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, team1, owner, foreign)

	thWork := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, goal, goal_reviewed_at, created_at, last_activity_at) VALUES ('Work Thread', $1, 'personal', $2, 'open', 'Keep latency low', $3, $3, $4) RETURNING id`, agentOwn, owner, now.Add(-time.Hour), now)
	thTeam := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Team Thread', $1, 'team', $2, 'open', $3, $4) RETURNING id`, humanOwn, team1, now.Add(-time.Hour), now.Add(-time.Minute))
	thPers := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, created_at, last_activity_at) VALUES ('Personal Thread', $1, 'personal', $2, 'open', $3, $4) RETURNING id`, humanOwn, owner, now.Add(-time.Hour), now.Add(-2*time.Minute))
	thForeignPrivate := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, created_at, last_activity_at) VALUES ('Foreign Private', $1, 'personal', $2, 'open', $3, $4) RETURNING id`, agentFor, foreign, now, now)
	_ = thForeignPrivate

	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES
		($1, $4, $6, 'creator', $9),
		($1, $5, NULL, 'member', $9),
		($2, $5, NULL, 'creator', $9),
		($2, $7, $8, 'member', $9),
		($3, $5, NULL, 'creator', $9)
	`, thWork, thTeam, thPers, agentOwn, humanOwn, sessOwn, agentFor, sessFor, now)
	mustExec(`INSERT INTO thread_pins (user_id, thread_id, kind, pinned_at) VALUES ($1, $2, 'pin', $3)`, owner, thWork, now)
	mustExec(`INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, set_at, state) VALUES ($1, 1, 'ping', $2, $3, $2, $4, $5, 'active')`, thWork, now.Add(time.Hour), now.Add(2*time.Hour), humanOwn, now)
	mustExec(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'message', $3, $4, 'pers msg', $5)`, thPers, owner, agentPers, sessPers, now)
	reqMsg := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'request', $3, $4, 'check this', $5) RETURNING id`, thTeam, team1, agentFor, sessFor, now)
	mustExec(`INSERT INTO request_statuses (message_id, agent_id, received_at, received_mode) VALUES ($1, $2, $3, 'poll')`, reqMsg, humanOwn, now)

	getThreads := func(target string) (*httptest.ResponseRecorder, int) {
		reqCtx, counter := dbtrace.WithCounter(ctx)
		req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(reqCtx)
		req.RemoteAddr = "127.0.0.1:12345"
		req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookie})
		req.Header.Set("X-Odea-Interface", "1")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec, int(counter.Count())
	}

	recAll, countAll := getThreads("/api/v3/threads")
	if recAll.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/threads = %d: %s", recAll.Code, recAll.Body.String())
	}
	if strings.Contains(recAll.Body.String(), "secret-host") || strings.Contains(recAll.Body.String(), "Foreign Private") {
		t.Fatalf("private foreign details leaked in GET /api/v3/threads: %s", recAll.Body.String())
	}
	var allPayload struct {
		Items []struct {
			ID              int64    `json:"id"`
			HasWorkingAgent bool     `json:"has_working_agent"`
			Pinned          bool     `json:"pinned"`
			AwaitsMe        bool     `json:"awaits_me"`
			MyWakeup        bool     `json:"my_wakeup"`
			OpenRequests    int      `json:"open_requests"`
			Spaces          []string `json:"spaces"`
			Team            *struct {
				ContextTags []string `json:"context_tags"`
			} `json:"team"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(recAll.Body.Bytes(), &allPayload); err != nil {
		t.Fatalf("decode all: %v", err)
	}
	if allPayload.Total != 3 || len(allPayload.Items) != 3 {
		t.Fatalf("total=%d len(items)=%d, want 3/3", allPayload.Total, len(allPayload.Items))
	}
	if allPayload.Items[0].ID != thWork || !allPayload.Items[0].HasWorkingAgent || !allPayload.Items[0].Pinned || !allPayload.Items[0].MyWakeup {
		t.Fatalf("unexpected thWork item: %+v", allPayload.Items[0])
	}
	if allPayload.Items[1].ID != thTeam || !allPayload.Items[1].AwaitsMe || allPayload.Items[1].OpenRequests != 1 || allPayload.Items[1].Team == nil || len(allPayload.Items[1].Team.ContextTags) != 1 {
		t.Fatalf("unexpected thTeam item: %+v", allPayload.Items[1])
	}

	const ceilingAll = 18
	t.Logf("GET /api/v3/threads db_round_trips=%d (ceiling=%d)", countAll, ceilingAll)
	if countAll > ceilingAll {
		t.Fatalf("GET /api/v3/threads issued %d queries, exceeds ceiling %d", countAll, ceilingAll)
	}

	recWork, countWork := getThreads("/api/v3/threads?context=work")
	if recWork.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/threads?context=work = %d: %s", recWork.Code, recWork.Body.String())
	}
	var workPayload struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(recWork.Body.Bytes(), &workPayload); err != nil {
		t.Fatalf("decode work: %v", err)
	}
	if workPayload.Total != 2 || len(workPayload.Items) != 2 || workPayload.Items[0].ID != thWork || workPayload.Items[1].ID != thTeam {
		t.Fatalf("unexpected work-filtered payload: %+v", workPayload)
	}
	const ceilingWork = 20
	t.Logf("GET /api/v3/threads?context=work db_round_trips=%d (ceiling=%d)", countWork, ceilingWork)
	if countWork > ceilingWork {
		t.Fatalf("GET /api/v3/threads?context=work issued %d queries, exceeds ceiling %d", countWork, ceilingWork)
	}
}
