package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimehttp "odea/server/internal/adapters/httpapi/runtime"
	"odea/server/internal/adapters/postgres"
	handoffapp "odea/server/internal/app/handoff"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestConnectorMetricsAndActivityRoutesStayO1SQLPG(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	now := time.Date(2026, 12, 30, 12, 0, 30, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machineRepo := postgres.NewMachineRepo(pool)
	sessionRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
	eph := postgres.NewEphemeralStore(pool, clk)
	bus := postgres.NewEventBus(pool)
	t.Cleanup(func() { _ = bus.Close() })

	msgSvc := testmessaging.New(txMgr, msgRepo, authRepo, bus, clk)
	launchSvc := testorchestration.New(txMgr, orchRepo, machineRepo, sessionRepo, msgSvc, bus, clk)
	handoffStores := testorchestration.HandoffStores(orchRepo)
	handoffStores.AutoHandoffQueue = orchRepo
	handoffSvc := handoffapp.NewService(txMgr, handoffStores, sessionRepo, msgSvc, bus, clk, launchSvc)
	handoffSvc.SetEphemeralStore(eph)
	runtimeSvc := testorchestration.NewRuntime(txMgr, orchRepo, sessionRepo, msgSvc, bus, clk, launchSvc, handoffSvc)
	runtimeSvc.SetEphemeralStore(eph)

	mux := http.NewServeMux()
	runtimehttp.Register(mux, runtimehttp.Deps{
		Runtime:                        runtimeSvc,
		Handoffs:                       handoffSvc,
		PublishSessionTeamUIEventAsync: func(context.Context, []int64, domain.LiveEvent) {},
		ServedVersionForMachine:        func(string) string { return "1.0.0" },
		BuildConnectorAction:           func(context.Context, domain.Action) apiv3.Action { return apiv3.Action{} },
	})

	owner, err := authRepo.CreateUser(ctx, domain.User{
		Login: "alice_o1", DisplayName: "Alice", Email: "alice-o1@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	mach, err := machineRepo.CreateMachine(ctx, domain.Machine{
		OwnerUserID: owner.ID, Name: "o1-box", Kind: "machine", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: owner.ID, MachineID: mach.ID, MachineName: mach.Name}

	createSessions := func(prefix string, count int) []int64 {
		t.Helper()
		const alphabet = "abcdefghjkmnpqrstuvwxyz"
		ids := make([]int64, count)
		for i := 0; i < count; i++ {
			agent, aErr := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "claude-code", fmt.Sprintf("%s-%02d", prefix, i), "odea", now)
			if aErr != nil {
				t.Fatalf("create agent: %v", aErr)
			}
			code := fmt.Sprintf("%saa%c", prefix, alphabet[i%len(alphabet)])
			sess, sErr := sessionRepo.CreateSession(ctx, domain.Session{
				AgentID: agent.ID, Code: code, Adapter: "claude", WakeMode: "push",
				Model: "claude-opus-4", StartedAt: now,
			})
			if sErr != nil {
				t.Fatalf("create session: %v", sErr)
			}
			ids[i] = sess.ID
		}
		return ids
	}

	ids2 := createSessions("sa", 2)
	ids10 := createSessions("sb", 10)

	doPut := func(path string, payload any) int64 {
		t.Helper()
		raw, mErr := json.Marshal(payload)
		if mErr != nil {
			t.Fatalf("marshal %s: %v", path, mErr)
		}
		tracedCtx, counter := dbtrace.WithCounter(context.WithValue(ctx, httpx.ActorContextKey{}, actor))
		req := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(raw)).WithContext(tracedCtx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d: %s", path, rec.Code, rec.Body.String())
		}
		return counter.Count()
	}

	buildMetricsPayload := func(ids []int64) map[string]any {
		sessions := make([]map[string]any, len(ids))
		for i, id := range ids {
			sessions[i] = map[string]any{
				"session_id": id,
				"tool":       "claude-code",
				"metrics": map[string]any{
					"model":        "claude-opus-4",
					"reasoning":    "high",
					"context_used": 12000 + i*100,
					"context_max":  200000,
					"in_turn":      false,
					"nature":       "fill",
					"state":        "ok",
				},
			}
		}
		return map[string]any{"sessions": sessions}
	}

	buildActivityPayload := func(ids []int64, step int) map[string]any {
		since := now.Add(-10 * time.Second).Format(time.RFC3339)
		sessions := make([]map[string]any, len(ids))
		for i, id := range ids {
			state := "working"
			if i%2 == 0 {
				state = "idle"
			}
			sessions[i] = map[string]any{
				"session_id": id,
				"activity": map[string]any{
					"state": state,
					"since": since,
				},
				"tokens": map[string]any{
					"input":    1000*step + i,
					"output":   200*step + i,
					"requests": step,
				},
			}
		}
		return map[string]any{"sessions": sessions}
	}

	_ = doPut("/api/v3/connector/sessions/metrics", buildMetricsPayload(ids2))
	_ = doPut("/api/v3/connector/sessions/metrics", buildMetricsPayload(ids10))

	metricsN2 := doPut("/api/v3/connector/sessions/metrics", buildMetricsPayload(ids2))
	metricsN10 := doPut("/api/v3/connector/sessions/metrics", buildMetricsPayload(ids10))
	if metricsN10 != metricsN2 {
		t.Fatalf("PUT /api/v3/connector/sessions/metrics SQL count grew: N=2=%d, N=10=%d", metricsN2, metricsN10)
	}

	actFirstN2 := doPut("/api/v3/connector/activity", buildActivityPayload(ids2, 1))
	actFirstN10 := doPut("/api/v3/connector/activity", buildActivityPayload(ids10, 1))
	if actFirstN10 != actFirstN2 {
		t.Fatalf("PUT /api/v3/connector/activity (first push) SQL count grew: N=2=%d, N=10=%d", actFirstN2, actFirstN10)
	}

	actSteadyN2 := doPut("/api/v3/connector/activity", buildActivityPayload(ids2, 2))
	actSteadyN10 := doPut("/api/v3/connector/activity", buildActivityPayload(ids10, 2))
	if actSteadyN10 != actSteadyN2 {
		t.Fatalf("PUT /api/v3/connector/activity (steady) SQL count grew: N=2=%d, N=10=%d", actSteadyN2, actSteadyN10)
	}
}

func TestPostgresUpsertPresencesBatchParityAndLastBusyMonotonicPG(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	newerBusy := now.Add(-5 * time.Second)
	olderBusy := now.Add(-30 * time.Second)
	inTurnTrue := true
	inTurnFalse := false

	store := postgres.NewEphemeralStore(pool, ports.NewFakeClock(now))

	err := store.UpsertPresencesBatch(ctx, []ports.SessionPresence{
		{SessionID: 20, LastSeenAt: now, ActivityState: "working", LastBusyAt: &olderBusy, InTurn: &inTurnTrue},
		{SessionID: 10, LastSeenAt: now, ActivityState: "working", LastBusyAt: &newerBusy, InTurn: &inTurnTrue},
	}, 5*time.Minute)
	if err != nil {
		t.Fatalf("UpsertPresencesBatch seed: %v", err)
	}

	err = store.UpsertPresencesBatch(ctx, []ports.SessionPresence{
		{SessionID: 10, LastSeenAt: now, ActivityState: "idle", LastBusyAt: &olderBusy, InTurn: &inTurnFalse},
		{SessionID: 20, LastSeenAt: now, ActivityState: "working", LastBusyAt: &newerBusy, InTurn: &inTurnTrue, ActivityBackground: true},
	}, 5*time.Minute)
	if err != nil {
		t.Fatalf("UpsertPresencesBatch update: %v", err)
	}

	got, err := store.GetPresences(ctx, []int64{10, 20})
	if err != nil || len(got) != 2 {
		t.Fatalf("GetPresences = (%+v, %v)", got, err)
	}
	if got[10].LastBusyAt == nil || !got[10].LastBusyAt.Equal(newerBusy) {
		t.Fatalf("session 10 last_busy_at regressed: got %v, want %v", got[10].LastBusyAt, newerBusy)
	}
	if got[20].LastBusyAt == nil || !got[20].LastBusyAt.Equal(newerBusy) || !got[20].ActivityBackground {
		t.Fatalf("session 20 not updated properly: %+v", got[20])
	}

	err = store.UpsertPresencesBatch(ctx, []ports.SessionPresence{
		{SessionID: 30, LastSeenAt: now, ActivityState: "working", LastBusyAt: &newerBusy},
		{SessionID: 30, LastSeenAt: now, ActivityState: "idle", LastBusyAt: &olderBusy},
	}, 5*time.Minute)
	if err != nil {
		t.Fatalf("UpsertPresencesBatch duplicates: %v", err)
	}
	p30, err := store.GetPresence(ctx, 30)
	if err != nil || p30 == nil || p30.ActivityState != "idle" || p30.LastBusyAt == nil || !p30.LastBusyAt.Equal(newerBusy) {
		t.Fatalf("session 30 after duplicate batch = (%+v, %v)", p30, err)
	}
}
