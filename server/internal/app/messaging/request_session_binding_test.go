package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestResolveNamedPostRecipientsBindsParticipatingSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	authorSessID := int64(101)
	targetAgentID := int64(20)
	targetSess1 := int64(201)
	targetSess2 := int64(202)
	humanAgentID := int64(30)

	actor := domain.Actor{
		Kind:        domain.ActorSession,
		UserID:      1,
		AgentID:     10,
		AgentName:   "sender",
		MachineName: "workstation",
		SessionID:   authorSessID,
		SessionCode: "snd01",
	}
	author := resolvedActorIdentity{
		agentID:   10,
		sessionID: &authorSessID,
		handle:    "sender@workstation",
	}
	thread := domain.Thread{ID: 77}

	baseAgents := map[string]domain.Agent{
		"sender@workstation": {ID: 10, Name: "sender", AgentType: "gemini"},
		"worker@workstation": {ID: targetAgentID, Name: "worker", AgentType: "claude"},
		"human@odea":         {ID: humanAgentID, Name: "human", AgentType: "human"},
	}

	t.Run("binds nil-session non-human target to sole participating session in thread", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			agents: baseAgents,
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, SessionCode: "snd01", AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: &targetSess1, SessionCode: "wrk01", SessionRole: "reviewer", AgentName: "worker", AgentType: "claude"},
			},
		}
		svc := NewService(nil, Stores{AgentResolution: repo, ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		got, _, err := svc.resolveNamedPostRecipients(ctx, actor, thread, author, PostMessageInput{
			RequestRecipients: []string{"worker@workstation"},
		}, now, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].sessionID == nil || *got[0].sessionID != targetSess1 {
			t.Fatalf("recipients = %+v, want sessionID=%d", got, targetSess1)
		}
		if got[0].sessionRole != "reviewer" {
			t.Fatalf("sessionRole = %q, want reviewer", got[0].sessionRole)
		}
	})

	t.Run("binds to sole participating session even when nil-session participant row also exists", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			agents: baseAgents,
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, SessionCode: "snd01", AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: nil, AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: &targetSess1, SessionCode: "wrk01", AgentName: "worker", AgentType: "claude"},
			},
		}
		svc := NewService(nil, Stores{AgentResolution: repo, ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		got, _, err := svc.resolveNamedPostRecipients(ctx, actor, thread, author, PostMessageInput{
			RequestRecipients: []string{"worker@workstation"},
		}, now, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].sessionID == nil || *got[0].sessionID != targetSess1 {
			t.Fatalf("recipients = %+v, want sessionID=%d", got, targetSess1)
		}
	})

	t.Run("does not bind to wrong session when multiple participating sessions exist with nil-session row", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			agents: baseAgents,
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, SessionCode: "snd01", AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: nil, AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: &targetSess1, SessionCode: "wrk01", AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: &targetSess2, SessionCode: "wrk02", AgentName: "worker", AgentType: "claude"},
			},
		}
		svc := NewService(nil, Stores{AgentResolution: repo, ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		got, _, err := svc.resolveNamedPostRecipients(ctx, actor, thread, author, PostMessageInput{
			RequestRecipients: []string{"worker@workstation"},
		}, now, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].sessionID != nil {
			t.Fatalf("recipients = %+v, want sessionID=nil when multiple sessions exist", got)
		}
	})

	t.Run("refuses bare target when multiple participating sessions exist without nil-session row", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			agents: baseAgents,
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, SessionCode: "snd01", AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: &targetSess1, SessionCode: "wrk01", AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: targetAgentID, SessionID: &targetSess2, SessionCode: "wrk02", AgentName: "worker", AgentType: "claude"},
			},
		}
		svc := NewService(nil, Stores{AgentResolution: repo, ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		_, _, err := svc.resolveNamedPostRecipients(ctx, actor, thread, author, PostMessageInput{
			RequestRecipients: []string{"worker@workstation"},
		}, now, loader)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeRecipientNotParticipant {
			t.Fatalf("err = %v, want %s", err, apiv3.CodeRecipientNotParticipant)
		}
	})

	t.Run("keeps human target sessionID nil", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			agents: baseAgents,
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, SessionCode: "snd01", AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: humanAgentID, SessionID: nil, AgentName: "human", AgentType: "human"},
			},
		}
		svc := NewService(nil, Stores{AgentResolution: repo, ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		got, _, err := svc.resolveNamedPostRecipients(ctx, actor, thread, author, PostMessageInput{
			RequestRecipients: []string{"human@odea"},
		}, now, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].sessionID != nil {
			t.Fatalf("recipients = %+v, want human sessionID=nil", got)
		}
	})
}

func TestResolveAllPostRecipientsBindsAndDeduplicatesParticipatingSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	authorSessID := int64(101)
	agentB := int64(20)
	sessB1 := int64(201)
	sessB2 := int64(202)
	humanID := int64(30)

	author := resolvedActorIdentity{
		agentID:   10,
		sessionID: &authorSessID,
		handle:    "sender@workstation",
	}
	thread := domain.Thread{ID: 88}

	t.Run("binds nil-session row to sole participating session and deduplicates", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: agentB, SessionID: nil, AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: agentB, SessionID: &sessB1, AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: humanID, SessionID: nil, AgentName: "human", AgentType: "human"},
			},
		}
		svc := NewService(nil, Stores{ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		got, err := svc.resolveAllPostRecipients(ctx, thread, author, PostMessageInput{}, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len(recipients) = %d, want 2: %+v", len(got), got)
		}
		if got[0].agentID != agentB || got[0].sessionID == nil || *got[0].sessionID != sessB1 {
			t.Fatalf("got[0] = %+v, want agent=%d session=%d", got[0], agentB, sessB1)
		}
		if got[1].agentID != humanID || got[1].sessionID != nil {
			t.Fatalf("got[1] = %+v, want human sessionID=nil", got[1])
		}
	})

	t.Run("does not bind nil-session row when multiple participating sessions exist", func(t *testing.T) {
		repo := &stubSelfRequestRepo{
			parts: []domain.ThreadParticipant{
				{ThreadID: thread.ID, AgentID: 10, SessionID: &authorSessID, AgentName: "sender", AgentType: "gemini"},
				{ThreadID: thread.ID, AgentID: agentB, SessionID: nil, AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: agentB, SessionID: &sessB1, AgentName: "worker", AgentType: "claude"},
				{ThreadID: thread.ID, AgentID: agentB, SessionID: &sessB2, AgentName: "worker", AgentType: "claude"},
			},
		}
		svc := NewService(nil, Stores{ParticipantReads: repo}, nil, nil, nil)
		loader := &lazyPostParts{service: svc, threadID: thread.ID}
		got, err := svc.resolveAllPostRecipients(ctx, thread, author, PostMessageInput{}, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("len(recipients) = %d, want 3: %+v", len(got), got)
		}
		if got[0].sessionID != nil {
			t.Fatalf("got[0].sessionID = %v, want nil", got[0].sessionID)
		}
		if got[1].sessionID == nil || *got[1].sessionID != sessB1 || got[2].sessionID == nil || *got[2].sessionID != sessB2 {
			t.Fatalf("got[1..2] = %+v, want %d and %d", got[1:], sessB1, sessB2)
		}
	})
}
