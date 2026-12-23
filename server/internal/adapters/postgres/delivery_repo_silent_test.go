package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// The SQL silent filter and domain.IsSilentSystemEvent must agree: a condition
// that turns NULL on a missing key drops an event that has to be delivered.
func TestSilentSystemFilterMatchesDomainRulePG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	sessionRepo := postgres.NewSessionRepo(pool)

	user, err := postgres.NewAuthRepo(pool).CreateUser(ctx, domain.User{
		Login: "silent_owner", DisplayName: "Owner", Email: "silent@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	mach, err := postgres.NewMachineRepo(pool).CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID, Name: "host-silent", Kind: "machine", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	agent, err := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "claude-code", "reader", "agora", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	sess, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: agent.ID, Code: "sf001", Adapter: "claude-code", WakeMode: "push", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	var threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (owner_user_id, subject, created_by, scope, state, created_at)
		VALUES ($1, 'Silent filter thread', $2, 'personal', 'open', $3)
		RETURNING id
	`, user.ID, agent.ID, now).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role)
		VALUES ($1, $2, $3, 'member')
	`, threadID, agent.ID, sess.ID); err != nil {
		t.Fatalf("insert participant: %v", err)
	}

	cases := []struct {
		event string
		data  string
	}{
		{"goal", `{"goal":"Ship v1","qui":"worker@box"}`},
		{"goal", `{"goal":"Ship v1","confirmed":false}`},
		{"goal", `{"goal":"Ship v1","confirmed":true}`},
		{"goal", `{"but":"Ship v1","reconfirme":true}`},
		{"renamed", `{"session":"worker#abc"}`},
		{"renamed", `{"old":"A","new":"B"}`},
		{"document", `{"action":"ready","title":"Spec"}`},
		{"document", `{"files":2}`},
		{"document", `{"title":"Spec","by":"worker"}`},
		{"block_status", `{"block":1}`},
		{"block_remark", `{"bloc":1}`},
		{"document_remark", `{"document":9}`},
		{"effort", `{"session":"worker#abc"}`},
		{"end_warned", `{"session":"worker#abc"}`},
		{"waiting_turn", `{"session":"worker#abc"}`},
		{"invited", `{"successor":"worker#xyz"}`},
		{"invited", `{"by":"credit_exhausted"}`},
		{"invited", `{"invite":"peer@host","by":"worker"}`},
		{"closed", `{"conclusion":"Done"}`},
	}

	ids := make([]int64, len(cases))
	for i, tc := range cases {
		if err := pool.QueryRow(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data, created_at)
			VALUES ($1, $2, 'system', 'line', $3, $4::jsonb, $5)
			RETURNING id
		`, threadID, user.ID, tc.event, tc.data, now.Add(time.Duration(i)*time.Second)).Scan(&ids[i]); err != nil {
			t.Fatalf("insert %s %s: %v", tc.event, tc.data, err)
		}
	}

	items, err := postgres.NewOrchestrationRepo(pool).FetchUndeliveredItems(ctx,
		domain.DeliverySessionState{SessionID: sess.ID, AgentID: agent.ID}, 0, 0, 50)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems: %v", err)
	}
	delivered := make(map[int64]bool, len(items))
	for _, it := range items {
		delivered[it.MessageID] = true
	}

	for i, tc := range cases {
		want := !domain.IsSilentSystemEvent(tc.event, []byte(tc.data))
		if delivered[ids[i]] != want {
			t.Errorf("%s %s: delivered = %v, want %v", tc.event, tc.data, delivered[ids[i]], want)
		}
	}
}
