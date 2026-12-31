package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	runtimeports "odea/server/internal/ports/runtime"
)

// The stored messages.silent flag and the delivery/pending queries must agree
// with domain.IsSilentSystemEvent across every event shape, including the three
// formerly divergent cases (invited by credit_moved, invited requested without
// by/pending, and JSON null-valued keys).
func TestSilentSystemFilterMatchesDomainRulePG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	sessionRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)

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
		{"goal", `{"goal":"Ship v1","confirmed":"true"}`},
		{"goal", `{"goal":"Ship v1","confirmed":null}`},
		{"goal", `{"goal":"Ship v1","confirmed":true}`},
		{"goal", `{"but":"Ship v1","reconfirme":true}`},
		{"renamed", `{"session":"worker#abc"}`},
		{"renamed", `{"session":null}`},
		{"renamed", `{"access":"free"}`},
		{"renamed", `{"acces":"libre"}`},
		{"renamed", `{"old":"A","new":"B"}`},
		{"document", `{"action":"ready","title":"Spec"}`},
		{"document", `{"files":2}`},
		{"document", `{"files":null}`},
		{"document", `{"archive_action":"archived"}`},
		{"document", `{"pin_action":"pinned"}`},
		{"document", `{"title":"Spec","by":"worker"}`},
		{"block_status", `{"block":1}`},
		{"block_status", `{"block":null}`},
		{"block_remark", `{"bloc":1}`},
		{"block_remark", `{"bloc":null}`},
		{"document_remark", `{"document":9}`},
		{"document_remark", `{"document":null}`},
		{"effort", `{"session":"worker#abc"}`},
		{"effort", `{"session":null}`},
		{"end_warned", `{"session":"worker#abc"}`},
		{"end_warned", `{"session":null}`},
		{"waiting_turn", `{"session":"worker#abc"}`},
		{"waiting_turn", ``},
		{"invited", `{"successor":"worker#xyz"}`},
		{"invited", `{"successor":null,"credit":null}`},
		{"invited", `{"by":"handoff"}`},
		{"invited", `{"by":"credit_exhausted"}`},
		{"invited", `{"by":"credit_moved"}`},
		{"invited", `{"cause":"credit_moved"}`},
		{"invited", `{"cause":"requested","actor":{"kind":"agent","name":"a@m"},"invitee":"b@m"}`},
		{"invited", `{"invite":"peer@host"}`},
		{"invited", `{"invite":"peer@host","by":"worker"}`},
		{"closed", `{"conclusion":"Done"}`},
	}

	ownerID := user.ID
	ids := make([]int64, len(cases))
	wantDeliveredCount := 0
	for i, tc := range cases {
		var raw json.RawMessage
		if tc.data != "" {
			raw = json.RawMessage(tc.data)
		}
		created, err := msgRepo.CreateMessage(ctx, domain.Message{
			ThreadID:    threadID,
			OwnerUserID: &ownerID,
			Kind:        domain.MessageKindSystem,
			Content:     "line",
			Event:       tc.event,
			EventData:   raw,
			CreatedAt:   now.Add(time.Duration(i) * time.Second),
		})
		if err != nil {
			t.Fatalf("create %s %s: %v", tc.event, tc.data, err)
		}
		ids[i] = created.ID
		if !domain.IsSilentSystemEvent(tc.event, []byte(tc.data)) {
			wantDeliveredCount++
		}
	}

	items, err := orchRepo.FetchUndeliveredItems(ctx,
		domain.DeliverySessionState{SessionID: sess.ID, AgentID: agent.ID}, 0, 0, 100)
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

	pending, err := sessionRepo.CountInboxPending(ctx, agent.ID, sess.ID, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("CountInboxPending: %v", err)
	}
	if pending != wantDeliveredCount {
		t.Errorf("CountInboxPending = %d, want %d", pending, wantDeliveredCount)
	}

	// After advancing past all delivered rows, posting a silent system message
	// must keep ListSessionsMaybePending and CountInboxPending empty.
	maxID := ids[len(ids)-1]
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode)
		VALUES ($1, $2, $3, 'push')
	`, sess.ID, threadID, maxID); err != nil {
		t.Fatalf("seed receipt: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET inbox_msg_cursor = $1 WHERE id = $2`, maxID, sess.ID); err != nil {
		t.Fatalf("advance cursor: %v", err)
	}
	silentID, err := orchRepo.PostThreadSystemMessage(ctx, threadID, "credit moved", "invited", []byte(`{"by":"credit_moved"}`), now.Add(time.Hour))
	if err != nil {
		t.Fatalf("PostThreadSystemMessage silent: %v", err)
	}
	var lastID int64
	if err := pool.QueryRow(ctx, `SELECT last_message_id FROM threads WHERE id = $1`, threadID).Scan(&lastID); err != nil || lastID != silentID {
		t.Errorf("last_message_id = %d (%v), want the new line %d", lastID, err, silentID)
	}
	maybePending, err := orchRepo.ListSessionsMaybePending(ctx, []runtimeports.DeliveryProbe{
		{SessionID: sess.ID, AgentID: agent.ID, AfterMsgID: maxID},
	})
	if err != nil {
		t.Fatalf("ListSessionsMaybePending: %v", err)
	}
	if maybePending[sess.ID] {
		t.Errorf("ListSessionsMaybePending = true after silent credit_moved line, want false")
	}
	pendingAfter, err := sessionRepo.CountInboxPending(ctx, agent.ID, sess.ID, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("CountInboxPending after silent: %v", err)
	}
	if pendingAfter != 0 {
		t.Errorf("CountInboxPending after silent = %d, want 0", pendingAfter)
	}
}
