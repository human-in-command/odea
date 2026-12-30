package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
)

func TestSharedAttachmentIsVisibleOnlyThroughALiveMessage(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	authRepo := postgres.NewAuthRepo(pool)
	machineRepo := postgres.NewMachineRepo(pool)
	sessionRepo := postgres.NewSessionRepo(pool)
	contentRepo := postgres.NewContentRepo(pool)
	bus := postgres.NewEventBus(pool)
	t.Cleanup(func() { _ = bus.Close() })
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	svc := testmessaging.New(postgres.NewTxManager(pool), postgres.NewMessagingRepo(pool), authRepo, bus, ports.NewFakeClock(now))

	user, err := authRepo.CreateUser(ctx, domain.User{
		Login: "share_owner", DisplayName: "Owner", Email: "share@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machine, err := machineRepo.CreateMachine(ctx, domain.Machine{OwnerUserID: user.ID, Name: "box", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	agent, err := sessionRepo.GetOrCreateAgent(ctx, machine.ID, "claude", "sender", "repo", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	session, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: agent.ID, Code: "shr01", Adapter: "claude", WakeMode: "poll", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	peer, err := sessionRepo.GetOrCreateAgent(ctx, machine.ID, "codex", "peer", "repo", now)
	if err != nil {
		t.Fatalf("create peer agent: %v", err)
	}
	peerSession, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: peer.ID, Code: "shr02", Adapter: "codex", WakeMode: "poll", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("create peer session: %v", err)
	}
	actor := domain.Actor{
		Kind: domain.ActorSession, UserID: user.ID, MachineID: machine.ID, MachineName: machine.Name,
		SessionID: session.ID, SessionCode: session.Code, AgentID: agent.ID, AgentName: agent.Name,
	}
	threadIDs := make([]int64, 2)
	for i, subject := range []string{"Source", "Destination"} {
		thread, err := svc.CreateThread(ctx, actor, messagingapp.CreateThreadInput{
			Subject: subject, Goal: "Share a file", Participants: []string{"peer@box#" + peerSession.Code},
		})
		if err != nil {
			t.Fatalf("create thread %s: %v", subject, err)
		}
		threadIDs[i] = thread.ID
	}
	source, destination := threadIDs[0], threadIDs[1]

	att, err := contentRepo.CreateAttachment(ctx, domain.Attachment{
		ThreadID: source, Name: "a.png", ContentType: "image/png", SizeBytes: 3,
		SHA256: strings.Repeat("a", 64), ObjectKey: "threads/share-test/a.png",
		CreatedBy: agent.ID, CreatedSession: &session.ID,
	}, now)
	if err != nil {
		t.Fatalf("create attachment: %v", err)
	}
	if _, err := contentRepo.GetAttachment(ctx, destination, att.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("before sharing: err = %v, want not found", err)
	}

	message, err := svc.PostMessage(ctx, actor, messagingapp.PostMessageInput{ThreadID: destination, Content: "Shared file"})
	if err != nil {
		t.Fatalf("post message: %v", err)
	}
	if err := contentRepo.ShareAttachment(ctx, message.ID, att.ID); err != nil {
		t.Fatalf("share: %v", err)
	}
	shared, err := contentRepo.GetAttachment(ctx, destination, att.ID)
	if err != nil || shared.ThreadID != source || shared.ObjectKey != att.ObjectKey {
		t.Fatalf("after sharing: %+v err=%v", shared, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE messages SET archived_at = now() WHERE id = $1`, message.ID); err != nil {
		t.Fatalf("hide message: %v", err)
	}
	if _, err := contentRepo.GetAttachment(ctx, destination, att.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("hidden message: err = %v, want not found", err)
	}
}
