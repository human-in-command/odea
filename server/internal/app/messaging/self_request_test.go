package messaging

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type stubSelfRequestRepo struct {
	sessions map[string]domain.SessionDetail
	agents   map[string]domain.Agent
	parts    []domain.ThreadParticipant
}

func (r *stubSelfRequestRepo) ResolveAgentByHandle(_ context.Context, _ int64, agentName, machineName string) (domain.Agent, string, error) {
	key := agentName + "@" + machineName
	if ag, ok := r.agents[key]; ok {
		return ag, machineName, nil
	}
	return domain.Agent{}, "", domain.ErrNotFound
}

func (r *stubSelfRequestRepo) ResolveTeamMemberAgentByHandle(_ context.Context, _ int64, agentName, machineName string) (domain.Agent, string, error) {
	return r.ResolveAgentByHandle(context.Background(), 0, agentName, machineName)
}

func (r *stubSelfRequestRepo) ResolveSessionByCode(_ context.Context, _ int64, code string) (domain.SessionDetail, error) {
	if s, ok := r.sessions[code]; ok {
		return s, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (r *stubSelfRequestRepo) ResolveRelayToWrite(context.Context, int64, int64, string) (domain.SessionDetail, bool, bool, error) {
	return domain.SessionDetail{}, false, false, nil
}

func (r *stubSelfRequestRepo) ResolveHandoffSuccessor(_ context.Context, _, _ int64) (domain.SessionDetail, bool, error) {
	return domain.SessionDetail{}, false, nil
}

func (r *stubSelfRequestRepo) ListLiveSessionsByAgent(_ context.Context, _ int64, agentID int64) ([]domain.SessionDetail, error) {
	var out []domain.SessionDetail
	for _, s := range r.sessions {
		if s.AgentID == agentID && s.EndedAt == nil {
			out = append(out, s)
		}
	}
	return out, nil
}

func (r *stubSelfRequestRepo) ListParticipants(_ context.Context, _ int64) ([]domain.ThreadParticipant, error) {
	return append([]domain.ThreadParticipant(nil), r.parts...), nil
}

func (r *stubSelfRequestRepo) ListParticipantsByThreads(_ context.Context, _ []int64) (map[int64][]domain.ThreadParticipant, error) {
	return nil, nil
}

func (r *stubSelfRequestRepo) FindParticipant(_ context.Context, _ int64, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	for _, p := range r.parts {
		if p.AgentID != agentID {
			continue
		}
		if sessionID == nil && p.SessionID == nil {
			return p, true, nil
		}
		if sessionID != nil && p.SessionID != nil && *p.SessionID == *sessionID {
			return p, true, nil
		}
	}
	return domain.ThreadParticipant{}, false, nil
}

func (r *stubSelfRequestRepo) GetThreadMaxMessageID(_ context.Context, _ int64) (int64, error) {
	return 0, nil
}

func (r *stubSelfRequestRepo) CountThreadParticipants(_ context.Context, _ int64) (int, error) {
	return len(r.parts), nil
}

func TestResolveNamedPostRecipientsSelfRefusal(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	selfSessID := int64(101)
	parentSessID := int64(102)
	otherAgentID := int64(20)
	otherSessID := int64(201)

	actor := domain.Actor{
		Kind:        domain.ActorSession,
		UserID:      1,
		AgentID:     10,
		AgentName:   "dev-gemini",
		MachineName: "workstation",
		SessionID:   selfSessID,
		SessionCode: "abc12",
	}
	author := resolvedActorIdentity{
		agentID:   10,
		sessionID: &selfSessID,
		handle:    "dev-gemini@workstation",
	}
	th := domain.Thread{ID: 42}

	repo := &stubSelfRequestRepo{
		agents: map[string]domain.Agent{
			"dev-gemini@workstation": {ID: 10, Name: "dev-gemini", AgentType: "gemini"},
			"dev-codex@workstation":  {ID: otherAgentID, Name: "dev-codex", AgentType: "codex"},
		},
		sessions: map[string]domain.SessionDetail{
			"abc12": {
				ID:          selfSessID,
				Code:        "abc12",
				AgentID:     10,
				AgentName:   "dev-gemini",
				MachineName: "workstation",
				AgentType:   "gemini",
				OwnerUserID: 1,
			},
			"prnt1": {
				ID:          parentSessID,
				Code:        "prnt1",
				AgentID:     10,
				AgentName:   "dev-gemini",
				MachineName: "workstation",
				AgentType:   "gemini",
				OwnerUserID: 1,
				EndedAt:     &now,
			},
			"cdx11": {
				ID:          otherSessID,
				Code:        "cdx11",
				AgentID:     otherAgentID,
				AgentName:   "dev-codex",
				MachineName: "workstation",
				AgentType:   "codex",
				OwnerUserID: 1,
			},
		},
		parts: []domain.ThreadParticipant{
			{ThreadID: 42, AgentID: 10, SessionID: &selfSessID, SessionCode: "abc12", AgentName: "dev-gemini", AgentType: "gemini"},
			{ThreadID: 42, AgentID: otherAgentID, SessionID: &otherSessID, SessionCode: "cdx11", AgentName: "dev-codex", AgentType: "codex"},
		},
	}

	svc := NewService(nil, Stores{
		AgentResolution:  repo,
		ParticipantReads: repo,
	}, nil, nil, nil)

	assertSelfRefusal := func(t *testing.T, err error) {
		t.Helper()
		var ref *domain.Refusal
		if !errors.As(err, &ref) {
			t.Fatalf("err = %v, want *domain.Refusal", err)
		}
		if ref.HTTPStatus() != 409 {
			t.Errorf("status = %d, want 409", ref.HTTPStatus())
		}
		if ref.Code != apiv3.CodeSelfTarget {
			t.Errorf("code = %q, want %q", ref.Code, apiv3.CodeSelfTarget)
		}
		if !strings.Contains(ref.WhatToDo, "odea handoff abc12 --level <tier>") {
			t.Errorf("what_to_do = %q, want handoff command", ref.WhatToDo)
		}
	}

	t.Run("self session by code is refused", func(t *testing.T) {
		loader := &lazyPostParts{service: svc, threadID: th.ID}
		_, _, err := svc.resolveNamedPostRecipients(ctx, actor, th, author, PostMessageInput{
			RequestRecipients: []string{"dev-gemini@workstation#abc12"},
		}, now, loader)
		assertSelfRefusal(t, err)
	})

	t.Run("self agent without session code when no other session participates is refused", func(t *testing.T) {
		loader := &lazyPostParts{service: svc, threadID: th.ID}
		_, _, err := svc.resolveNamedPostRecipients(ctx, actor, th, author, PostMessageInput{
			RequestRecipients: []string{"dev-gemini@workstation"},
		}, now, loader)
		assertSelfRefusal(t, err)
	})

	t.Run("multi-recipient including self and another agent is allowed", func(t *testing.T) {
		loader := &lazyPostParts{service: svc, threadID: th.ID}
		got, _, err := svc.resolveNamedPostRecipients(ctx, actor, th, author, PostMessageInput{
			RequestRecipients: []string{"dev-gemini@workstation#abc12", "dev-codex@workstation#cdx11"},
		}, now, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len(recipients) = %d, want 2", len(got))
		}
	})

	t.Run("other session of same agent is allowed", func(t *testing.T) {
		repoWithParent := *repo
		repoWithParent.sessions = map[string]domain.SessionDetail{
			"abc12": repo.sessions["abc12"],
			"prnt1": {
				ID:          parentSessID,
				Code:        "prnt1",
				AgentID:     10,
				AgentName:   "dev-gemini",
				MachineName: "workstation",
				AgentType:   "gemini",
				OwnerUserID: 1,
			},
		}
		repoWithParent.parts = append(append([]domain.ThreadParticipant(nil), repo.parts...),
			domain.ThreadParticipant{ThreadID: 42, AgentID: 10, SessionID: &parentSessID, SessionCode: "prnt1", AgentName: "dev-gemini", AgentType: "gemini"},
		)
		svcParent := NewService(nil, Stores{
			AgentResolution:  &repoWithParent,
			ParticipantReads: &repoWithParent,
		}, nil, nil, nil)
		loader := &lazyPostParts{service: svcParent, threadID: th.ID}
		got, _, err := svcParent.resolveNamedPostRecipients(ctx, actor, th, author, PostMessageInput{
			RequestRecipients: []string{"dev-gemini@workstation#prnt1"},
		}, now, loader)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].sessionID == nil || *got[0].sessionID != parentSessID {
			t.Fatalf("recipients = %+v, want parent session", got)
		}
	})
}
