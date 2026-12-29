package postgres_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestOpenRequestsResumeReadsDecryptedFilteredAndMasked(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	ring := mustRing(t, "v1", 0x31, nil)
	messaging := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)

	seedUser := func(login string) int64 {
		return pgSeedOne(t, ctx, pool, `
			INSERT INTO users (login, display_name, email, state)
			VALUES ($1, $1, $2, 'active') RETURNING id`, login, login+"@example.test")
	}
	seedAgent := func(userID int64, machine, name string) int64 {
		machineID := pgSeedOne(t, ctx, pool, `
			INSERT INTO machines (owner_user_id, name, kind, created_at)
			VALUES ($1, $2, 'machine', $3) RETURNING id`, userID, machine, now)
		return pgSeedOne(t, ctx, pool, `
			INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
			VALUES ($1, $2, 'codex', 'demo/repo', $3, $3) RETURNING id`, machineID, name, now)
	}
	ownerID, otherID := seedUser("open-owner"), seedUser("open-other")
	readerID := seedAgent(ownerID, "reader-box", "reader")
	foreignID := seedAgent(otherID, "hidden-box", "hidden-worker")
	sessionID := pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'opn01', 'Dev', 'codex', 'push', $2, $2) RETURNING id`, readerID, now)

	thread, err := messaging.CreateThread(ctx, domain.Thread{
		Subject: "Open requests", CreatedBy: readerID, CreatedSession: &sessionID, CreatedAt: now,
		Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, Access: domain.ThreadAccessFree,
	})
	if err != nil {
		t.Fatalf("create thread: %v", err)
	}
	post := func(content string) int64 {
		m, err := messaging.CreateMessage(ctx, domain.Message{
			ThreadID: thread.ID, OwnerUserID: &ownerID, Kind: domain.MessageKindRequest, AuthorAgent: &foreignID,
			Content: content, Options: []byte(`["Yes",{"label":"No"}]`), CreatedAt: now,
		})
		if err != nil {
			t.Fatalf("create request: %v", err)
		}
		if _, err := messaging.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: m.ID, AgentID: readerID, SessionID: &sessionID}); err != nil {
			t.Fatalf("create request status: %v", err)
		}
		return m.ID
	}
	beforeReadingPoint := post("before the reading point")
	kept := post("first line\n\nsecond line")
	for column, set := range map[string]string{
		"archived":  "archived_at = $2",
		"deleted":   "deleted_at = $2, deleted_reason = 'gone'",
		"withdrawn": "withdrawn_at = $2",
	} {
		id := post(column + " request")
		if _, err := pool.Exec(ctx, `UPDATE messages SET `+set+` WHERE id = $1`, id, now); err != nil {
			t.Fatalf("mark %s: %v", column, err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from)
		VALUES ($1, $2, $3, 'creator', $4, $5)`, thread.ID, readerID, sessionID, now, beforeReadingPoint+1); err != nil {
		t.Fatalf("insert participant: %v", err)
	}

	check := func(source string, requests []domain.OpenRequestResume) {
		t.Helper()
		if len(requests) != 1 || requests[0].ID != kept || requests[0].Content != "first line\n\nsecond line" ||
			!slices.Equal(requests[0].Options, []string{"Yes", "No"}) || requests[0].State != domain.WelcomeRequestStatePending {
			t.Fatalf("%s: open requests = %+v", source, requests)
		}
		if a := requests[0].Author; a == "" || strings.Contains(a, "hidden-box") {
			t.Errorf("%s: author of another owner = %q", source, a)
		}
	}
	recall := postgres.NewMemoryRecallRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
	waiting, err := recall.WaitingRequests(ctx,
		domain.Actor{UserID: ownerID, AgentID: readerID, SessionID: sessionID}, thread.ID, beforeReadingPoint+1)
	if err != nil {
		t.Fatalf("waiting requests: %v", err)
	}
	check("recall", waiting)

	inventory, err := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring).
		BuildSessionThreadInventory(ctx, sessionID, readerID, now)
	if err != nil || len(inventory) != 1 || inventory[0].RequestsUnread {
		t.Fatalf("inventory = (%+v, %v)", inventory, err)
	}
	check("inventory", inventory[0].RequestsForMe)

	if _, err := pool.Exec(ctx, `UPDATE messages SET content = 'not sealed' WHERE id = $1`, kept); err != nil {
		t.Fatalf("corrupt request: %v", err)
	}
	inventory, err = postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring).
		BuildSessionThreadInventory(ctx, sessionID, readerID, now)
	if err != nil || len(inventory) != 1 || !inventory[0].RequestsUnread || len(inventory[0].RequestsForMe) != 0 {
		t.Errorf("an unreadable request must be named: (%+v, %v)", inventory, err)
	}
}
