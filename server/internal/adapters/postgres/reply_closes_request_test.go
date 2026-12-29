package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
)

func TestReplyClosesOpenAgentRequestAndRemindsOnRemaining(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machineRepo := postgres.NewMachineRepo(pool)
	sessionRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	contentRepo := postgres.NewContentRepo(pool)
	bus := postgres.NewEventBus(pool)
	t.Cleanup(func() { _ = bus.Close() })

	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	svc := testmessaging.New(txMgr, msgRepo, authRepo, bus, ports.NewFakeClock(now))

	user, err := authRepo.CreateUser(ctx, domain.User{
		Login: "reply_close_owner", DisplayName: "Owner", Email: "reply_close@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	mach, err := machineRepo.CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID, Name: "box", Kind: "machine", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	senderAgent, err := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "claude", "sender", "repo", now)
	if err != nil {
		t.Fatalf("senderAgent: %v", err)
	}
	workerAgent, err := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "gemini", "worker", "repo", now)
	if err != nil {
		t.Fatalf("workerAgent: %v", err)
	}
	senderSess, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: senderAgent.ID, Code: "snd01", Adapter: "claude", WakeMode: "poll", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("senderSess: %v", err)
	}
	workerSess, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: workerAgent.ID, Code: "wrk01", Adapter: "gemini", WakeMode: "poll", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("workerSess: %v", err)
	}

	senderActor := domain.Actor{
		Kind: domain.ActorSession, UserID: user.ID, MachineID: mach.ID, MachineName: mach.Name,
		SessionID: senderSess.ID, SessionCode: senderSess.Code, AgentID: senderAgent.ID, AgentName: senderAgent.Name,
	}
	workerActor := domain.Actor{
		Kind: domain.ActorSession, UserID: user.ID, MachineID: mach.ID, MachineName: mach.Name,
		SessionID: workerSess.ID, SessionCode: workerSess.Code, AgentID: workerAgent.ID, AgentName: workerAgent.Name,
	}

	th, err := svc.CreateThread(ctx, senderActor, messagingapp.CreateThreadInput{
		Subject:      "Reply closes request",
		Goal:         "Verify explicit reply closes open requests",
		Participants: []string{"worker@box#wrk01"},
	})
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	req1, err := svc.PostMessage(ctx, senderActor, messagingapp.PostMessageInput{
		ThreadID:          th.ID,
		Content:           "First task",
		IsRequest:         true,
		RequestRecipients: []string{"worker@box#wrk01"},
	})
	if err != nil {
		t.Fatalf("post req1: %v", err)
	}
	req2, err := svc.PostMessage(ctx, senderActor, messagingapp.PostMessageInput{
		ThreadID:          th.ID,
		Content:           "Second task",
		IsRequest:         true,
		RequestRecipients: []string{"worker@box#wrk01"},
	})
	if err != nil {
		t.Fatalf("post req2: %v", err)
	}

	if _, err := svc.ListMessages(ctx, workerActor, messagingapp.ListMessagesInput{ThreadID: th.ID, Limit: 20}); err != nil {
		t.Fatalf("ListMessages: %v", err)
	}

	untargeted, err := svc.PostMessage(ctx, workerActor, messagingapp.PostMessageInput{
		ThreadID: th.ID,
		Content:  "Status update without explicit reply_to.",
	})
	if err != nil {
		t.Fatalf("untargeted PostMessage: %v", err)
	}
	if len(untargeted.Reminders) != 1 || untargeted.Reminders[0].Rule != domain.ConductRuleOpenRequests {
		t.Fatalf("untargeted reminders = %+v, want single open_requests", untargeted.Reminders)
	}
	st1, err := msgRepo.GetRequestStatusForActor(ctx, req1.ID, workerAgent.ID, &workerSess.ID)
	if err != nil || st1.DoneAt != nil {
		t.Fatalf("req1 should still be open after auto-defaulted reply, got %+v (err=%v)", st1, err)
	}

	reply1, err := svc.PostMessage(ctx, workerActor, messagingapp.PostMessageInput{
		ThreadID:   th.ID,
		Content:    "First task completed.",
		ReplyTo:    &req1.ID,
		ReplyToSet: true,
	})
	if err != nil {
		t.Fatalf("reply1: %v", err)
	}
	st1, err = msgRepo.GetRequestStatusForActor(ctx, req1.ID, workerAgent.ID, &workerSess.ID)
	if err != nil || st1.DoneAt == nil || st1.Result != "First task completed." {
		t.Fatalf("req1 status = %+v (err=%v), want done with result", st1, err)
	}
	if len(reply1.Reminders) != 1 || reply1.Reminders[0].Rule != domain.ConductRuleOpenRequests {
		t.Fatalf("reply1 reminders = %+v, want open_requests for req2", reply1.Reminders)
	}
	if strings.Contains(reply1.Reminders[0].Line, fmt.Sprintf("#%d", req1.ID)) ||
		!strings.Contains(reply1.Reminders[0].Line, fmt.Sprintf("#%d", req2.ID)) {
		t.Fatalf("reply1 reminder = %q, want only #%d", reply1.Reminders[0].Line, req2.ID)
	}

	if _, err := svc.UpdateRequestStatus(ctx, workerActor, messagingapp.UpdateRequestStatusInput{
		MessageID: req2.ID,
		State:     domain.RequestStateInProgress,
	}); err != nil {
		t.Fatalf("UpdateRequestStatus in_progress: %v", err)
	}
	att, err := contentRepo.CreateAttachment(ctx, domain.Attachment{
		ThreadID: th.ID, Name: "proof.txt",
		ContentType: "text/plain", SizeBytes: 4, SHA256: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		ObjectKey: "k1", CreatedBy: workerAgent.ID, CreatedSession: &workerSess.ID,
	}, now)
	if err != nil {
		t.Fatalf("CreateAttachment: %v", err)
	}
	reply2, err := svc.PostMessage(ctx, workerActor, messagingapp.PostMessageInput{
		ThreadID:   th.ID,
		Files:      []int64{att.ID},
		ReplyTo:    &req2.ID,
		ReplyToSet: true,
	})
	if err != nil {
		t.Fatalf("reply2 attachment-only: %v", err)
	}
	st2, err := msgRepo.GetRequestStatusForActor(ctx, req2.ID, workerAgent.ID, &workerSess.ID)
	wantFallback := fmt.Sprintf("answered in #%d", reply2.ID)
	if err != nil || st2.DoneAt == nil || st2.StartedAt == nil || st2.Result != wantFallback {
		t.Fatalf("req2 status = %+v (err=%v), want done with started_at and result %q", st2, err, wantFallback)
	}
	if len(reply2.Reminders) != 0 {
		t.Fatalf("reply2 reminders = %+v, want none once all open requests are closed", reply2.Reminders)
	}
}
