package launch_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testui"
	"odea/server/internal/testworker"
)

func TestWakeupsPauseSwitchAndBurstFreeResumePG17(t *testing.T) {
	pool, bus := testhttp.StartConnectorTestPG(t)
	ctx := context.Background()

	baseNow := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	clk := &testhttp.MutableClock{Current: baseNow}
	tx := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	gwRepo := postgres.NewGatewayRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)
	workerRepo := postgres.NewWorkerRepo(pool)
	eph := postgres.NewEphemeralStore(pool, clk)

	authSvc := authapp.NewService(tx, authapp.Stores{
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
	}, clk)
	uiSvc := testui.New(uiRepo, clk, "test-pause")
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	workerCfg := workerapp.DefaultConfig()
	workerCfg.Location = time.UTC
	workerSvc := testworker.New(tx, workerRepo, bus, eph, clk, logger, workerCfg)

	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:   "test-pause",
		Clock:     clk,
		Location:  time.UTC,
		Logger:    logger,
		DBReady:   true,
		Auth:      authSvc,
		UI:        uiSvc,
		EventBus:  bus,
		Ephemeral: eph,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	setupResp, setupBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "owner-a",
		"email":             "owner-a@example.test",
		"display_name":      "Owner A",
		"organization_name": "Org A",
		"personal_code":     "owner-a-secret-code-1234",
	}, map[string]string{"X-Odea-Interface": "1"})
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d body=%s", setupResp.StatusCode, string(setupBody))
	}
	var cookieHeader string
	for _, c := range setupResp.Cookies() {
		if c.Name == "__Host-odea_interface" {
			cookieHeader = c.Name + "=" + c.Value
		}
	}
	opHeaders := map[string]string{
		"Cookie":           cookieHeader,
		"X-Odea-Interface": "1",
	}

	var ownerAID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'owner-a'`).Scan(&ownerAID); err != nil {
		t.Fatalf("lookup owner-a: %v", err)
	}

	getResp, getBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/ui/settings/auto-handoff", nil, opHeaders)
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET settings status=%d body=%s", getResp.StatusCode, string(getBody))
	}
	var settings map[string]any
	if err := json.Unmarshal(getBody, &settings); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if settings["wakeups_paused"] != false {
		t.Fatalf("default wakeups_paused = %v, want false", settings["wakeups_paused"])
	}

	meResp, meBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/ui/me", nil, opHeaders)
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/me status=%d body=%s", meResp.StatusCode, string(meBody))
	}
	var mePayload map[string]any
	if err := json.Unmarshal(meBody, &mePayload); err != nil {
		t.Fatalf("decode /ui/me: %v", err)
	}
	mePrefs, _ := mePayload["preferences"].(map[string]any)
	if mePrefs["wakeups_paused"] != false {
		t.Fatalf("/ui/me preferences.wakeups_paused = %v, want false", mePrefs["wakeups_paused"])
	}

	seedOwner := func(userID int64, machineName, agentName, sessCode string) (agentID, sessionID, openThreadID int64) {
		var machineID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO machines (owner_user_id, name, kind, is_operator)
			VALUES ($1, $2, 'machine', TRUE)
			RETURNING id
		`, userID, machineName).Scan(&machineID); err != nil {
			t.Fatalf("seed machine %s: %v", machineName, err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO agents (machine_id, agent_type, name, repo)
			VALUES ($1, 'claude-code', $2, 'example/repo')
			RETURNING id
		`, machineID, agentName).Scan(&agentID); err != nil {
			t.Fatalf("seed agent %s: %v", agentName, err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'push', $3, $3)
			RETURNING id
		`, agentID, sessCode, baseNow).Scan(&sessionID); err != nil {
			t.Fatalf("seed session %s: %v", sessCode, err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO threads (subject, created_by, created_session, created_at, state, last_activity_at, scope, owner_user_id)
			VALUES ('Open Thread ' || $1, $2, $3, $4, 'open', $4, 'personal', $5)
			RETURNING id
		`, machineName, agentID, sessionID, baseNow, userID).Scan(&openThreadID); err != nil {
			t.Fatalf("seed open thread %s: %v", machineName, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'creator', $4)
		`, openThreadID, agentID, sessionID, baseNow); err != nil {
			t.Fatalf("seed participant %s: %v", machineName, err)
		}
		return agentID, sessionID, openThreadID
	}

	agentA, sessA, threadA := seedOwner(ownerAID, "host-a", "agent-a", "wka01")

	var closedThreadA int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, created_session, created_at, state, closed_at, last_activity_at, scope, owner_user_id)
		VALUES ('Closed Thread A', $1, $2, $3, 'closed', $3, $3, 'personal', $4)
		RETURNING id
	`, agentA, sessA, baseNow, ownerAID).Scan(&closedThreadA); err != nil {
		t.Fatalf("seed closed thread A: %v", err)
	}

	var ownerBID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('owner-b', 'Owner B', 'owner-b@example.test')
		RETURNING id
	`).Scan(&ownerBID); err != nil {
		t.Fatalf("seed owner-b: %v", err)
	}
	agentB, sessB, threadB := seedOwner(ownerBID, "host-b", "agent-b", "wkb01")

	putResp, putBody := testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/ui/settings/auto-handoff", map[string]any{
		"wakeups_paused": true,
	}, opHeaders)
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT wakeups_paused=true status=%d body=%s", putResp.StatusCode, string(putBody))
	}
	if err := json.Unmarshal(putBody, &settings); err != nil {
		t.Fatalf("decode put settings: %v", err)
	}
	if settings["wakeups_paused"] != true {
		t.Fatalf("wakeups_paused after PUT true = %v, want true", settings["wakeups_paused"])
	}

	// Seeded while paused at 10:00: A1 recurs every 5m until 11:00, A2 until 10:10, A3 and
	// A4 are one-shots at 10:02 and 10:04, A5 is on a closed thread, B1 is Owner B's.
	insertWakeup := func(threadID int64, num int, body string, first time.Time, intervalSec *int, ends, next time.Time, agentID, sessID int64) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO wakeups (
				thread_id, number, body, first_fire_at, interval_seconds, ends_at,
				next_fire_at, set_by_agent, set_by_session, state
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active')
			RETURNING id
		`, threadID, num, body, first, intervalSec, ends, next, agentID, sessID).Scan(&id); err != nil {
			t.Fatalf("insert wakeup %s: %v", body, err)
		}
		return id
	}

	interval5m := 300
	wkARecur := insertWakeup(threadA, 1, "A recurring still open", baseNow, &interval5m, baseNow.Add(time.Hour), baseNow, agentA, sessA)
	wkAEnded := insertWakeup(threadA, 2, "A recurring expired", baseNow, &interval5m, baseNow.Add(10*time.Minute), baseNow, agentA, sessA)
	wkAOne1 := insertWakeup(threadA, 3, "A one-shot 1", baseNow.Add(2*time.Minute), nil, baseNow.Add(2*time.Minute), baseNow.Add(2*time.Minute), agentA, sessA)
	wkAOne2 := insertWakeup(threadA, 4, "A one-shot 2", baseNow.Add(4*time.Minute), nil, baseNow.Add(4*time.Minute), baseNow.Add(4*time.Minute), agentA, sessA)
	wkAClosed := insertWakeup(closedThreadA, 1, "A closed thread", baseNow.Add(2*time.Minute), nil, baseNow.Add(2*time.Minute), baseNow.Add(2*time.Minute), agentA, sessA)
	wkBOne := insertWakeup(threadB, 1, "B one-shot", baseNow.Add(2*time.Minute), nil, baseNow.Add(2*time.Minute), baseNow.Add(2*time.Minute), agentB, sessB)

	clk.Advance(12 * time.Minute)
	if _, err := workerSvc.RunWakeupsTick(ctx); err != nil {
		t.Fatalf("RunWakeupsTick while paused: %v", err)
	}

	queryWakeup := func(id int64) (state domain.WakeupState, fireCount int, nextFire *time.Time, endReason *string) {
		var rawState string
		if err := pool.QueryRow(ctx, `
			SELECT state, fire_count, next_fire_at, end_reason
			FROM wakeups WHERE id = $1
		`, id).Scan(&rawState, &fireCount, &nextFire, &endReason); err != nil {
			t.Fatalf("query wakeup %d: %v", id, err)
		}
		return domain.WakeupState(rawState), fireCount, nextFire, endReason
	}

	for _, id := range []int64{wkARecur, wkAEnded, wkAOne1, wkAOne2} {
		st, fc, _, _ := queryWakeup(id)
		if st != domain.WakeupStateActive || fc != 0 {
			t.Fatalf("paused owner A wakeup %d = (state=%q, fire_count=%d), want (active, 0)", id, st, fc)
		}
	}
	if st, _, nextFire, reason := queryWakeup(wkAClosed); st != domain.WakeupStateStopped || nextFire != nil || reason == nil || *reason != "thread_closed" {
		t.Fatalf("closed-thread wakeup while paused = (state=%q, next=%v, reason=%v), want stopped/thread_closed", st, nextFire, reason)
	}
	if st, fc, _, _ := queryWakeup(wkBOne); st != domain.WakeupStateDone || fc != 1 {
		t.Fatalf("owner B wakeup = (state=%q, fire_count=%d), want (done, 1)", st, fc)
	}

	resumeAt := clk.Now().UTC()
	putResp, putBody = testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/ui/settings/auto-handoff", map[string]any{
		"wakeups_paused": false,
	}, opHeaders)
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT wakeups_paused=false status=%d body=%s", putResp.StatusCode, string(putBody))
	}

	// A1 moves to its next strictly future slot without firing.
	wantNextRecur := baseNow.Add(15 * time.Minute)
	if st, fc, nextFire, _ := queryWakeup(wkARecur); st != domain.WakeupStateActive || fc != 0 || nextFire == nil || !nextFire.Equal(wantNextRecur) {
		t.Fatalf("A1 after resume = (state=%q, fc=%d, next=%v), want (active, 0, %v)", st, fc, nextFire, wantNextRecur)
	}
	if st, fc, nextFire, reason := queryWakeup(wkAEnded); st != domain.WakeupStateStopped || fc != 0 || nextFire != nil || reason == nil || *reason != domain.WakeupEndReasonEndedDuringPause {
		t.Fatalf("A2 after resume = (state=%q, fc=%d, next=%v, reason=%v), want stopped/%s", st, fc, nextFire, reason, domain.WakeupEndReasonEndedDuringPause)
	}
	if st, fc, nextFire, _ := queryWakeup(wkAOne1); st != domain.WakeupStateActive || fc != 0 || nextFire == nil || !nextFire.Equal(resumeAt) {
		t.Fatalf("A3 after resume = (state=%q, fc=%d, next=%v), want (active, 0, %v)", st, fc, nextFire, resumeAt)
	}
	if st, fc, nextFire, _ := queryWakeup(wkAOne2); st != domain.WakeupStateActive || fc != 0 || nextFire == nil || !nextFire.Equal(resumeAt.Add(10*time.Second)) {
		t.Fatalf("A4 after resume = (state=%q, fc=%d, next=%v), want (active, 0, %v)", st, fc, nextFire, resumeAt.Add(10*time.Second))
	}

	if _, err := workerSvc.RunWakeupsTick(ctx); err != nil {
		t.Fatalf("RunWakeupsTick at resumeAt: %v", err)
	}
	if st, fc, _, _ := queryWakeup(wkAOne1); st != domain.WakeupStateDone || fc != 1 {
		t.Fatalf("A3 after tick@+0s = (state=%q, fc=%d), want (done, 1)", st, fc)
	}
	if st, fc, _, _ := queryWakeup(wkAOne2); st != domain.WakeupStateActive || fc != 0 {
		t.Fatalf("A4 after tick@+0s = (state=%q, fc=%d), want (active, 0)", st, fc)
	}
	if st, fc, _, _ := queryWakeup(wkARecur); st != domain.WakeupStateActive || fc != 0 {
		t.Fatalf("A1 after tick@+0s = (state=%q, fc=%d), want (active, 0)", st, fc)
	}

	clk.Advance(10 * time.Second)
	if _, err := workerSvc.RunWakeupsTick(ctx); err != nil {
		t.Fatalf("RunWakeupsTick at resumeAt+10s: %v", err)
	}
	if st, fc, _, _ := queryWakeup(wkAOne2); st != domain.WakeupStateDone || fc != 1 {
		t.Fatalf("A4 after tick@+10s = (state=%q, fc=%d), want (done, 1)", st, fc)
	}
	if st, fc, _, _ := queryWakeup(wkARecur); st != domain.WakeupStateActive || fc != 0 {
		t.Fatalf("A1 after tick@+10s = (state=%q, fc=%d), want (active, 0)", st, fc)
	}
}
