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

type stubSuccessorRepo struct {
	stubSelfRequestRepo
	successors map[int64]domain.SessionDetail
}

func (r *stubSuccessorRepo) ResolveRelayToWrite(context.Context, int64, int64, string) (domain.SessionDetail, bool, bool, error) {
	return domain.SessionDetail{}, false, false, nil
}

func (r *stubSuccessorRepo) ResolveHandoffSuccessor(_ context.Context, _ int64, sessionID int64) (domain.SessionDetail, bool, error) {
	s, ok := r.successors[sessionID]
	return s, ok, nil
}

func TestResolveTargetBySessionCodeFollowsHandoffSuccessors(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	actor := domain.Actor{
		Kind:        domain.ActorSession,
		UserID:      1,
		AgentID:     10,
		AgentName:   "sender",
		MachineName: "box-a",
		SessionID:   100,
		SessionCode: "snd1",
	}

	makeSess := func(id int64, code string, ended bool) domain.SessionDetail {
		var endPtr *time.Time
		if ended {
			endPtr = &now
		}
		return domain.SessionDetail{
			Session: domain.Session{
				ID:      id,
				AgentID: 20,
				Code:    code,
				EndedAt: endPtr,
			},
			AgentName:   "worker",
			AgentType:   "codex",
			MachineName: "box-a",
			OwnerUserID: 1,
		}
	}

	t.Run("single-hop handoff resolves to live successor", func(t *testing.T) {
		s1 := makeSess(201, "old1a", true)
		s2 := makeSess(202, "new2b", false)
		repo := &stubSuccessorRepo{
			stubSelfRequestRepo: stubSelfRequestRepo{
				sessions: map[string]domain.SessionDetail{"old1a": s1, "new2b": s2},
			},
			successors: map[int64]domain.SessionDetail{201: s2},
		}
		svc := NewService(nil, Stores{AgentResolution: repo}, nil, nil, nil)
		got, err := svc.resolveTarget(ctx, actor, "#old1a")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.sessionID == nil || *got.sessionID != 202 {
			t.Fatalf("sessionID = %v, want 202", got.sessionID)
		}
		if got.redirect == nil || got.redirect.FromCode != "old1a" || got.redirect.ToCode != "new2b" {
			t.Fatalf("redirect = %+v, want old1a->new2b", got.redirect)
		}
	})

	t.Run("multi-hop handoff resolves to final live successor", func(t *testing.T) {
		s1 := makeSess(201, "hop1a", true)
		s2 := makeSess(202, "hop2b", true)
		s3 := makeSess(203, "hop3c", false)
		repo := &stubSuccessorRepo{
			stubSelfRequestRepo: stubSelfRequestRepo{
				sessions: map[string]domain.SessionDetail{"hop1a": s1, "hop2b": s2, "hop3c": s3},
			},
			successors: map[int64]domain.SessionDetail{201: s2, 202: s3},
		}
		svc := NewService(nil, Stores{AgentResolution: repo}, nil, nil, nil)
		got, err := svc.resolveTarget(ctx, actor, "worker@box-a#hop1a")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.sessionID == nil || *got.sessionID != 203 {
			t.Fatalf("sessionID = %v, want 203", got.sessionID)
		}
		if got.redirect == nil || got.redirect.FromCode != "hop1a" || got.redirect.ToCode != "hop3c" {
			t.Fatalf("redirect = %+v, want hop1a->hop3c", got.redirect)
		}
	})

	t.Run("dead-end ended session fails with session_ended", func(t *testing.T) {
		s1 := makeSess(201, "dead1", true)
		s2 := makeSess(202, "dead2", true)
		repo := &stubSuccessorRepo{
			stubSelfRequestRepo: stubSelfRequestRepo{
				sessions: map[string]domain.SessionDetail{"dead1": s1, "dead2": s2},
			},
			successors: map[int64]domain.SessionDetail{201: s2},
		}
		svc := NewService(nil, Stores{AgentResolution: repo}, nil, nil, nil)
		_, err := svc.resolveTarget(ctx, actor, "#dead1")
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeSessionEnded {
			t.Fatalf("err = %v, want session_ended refusal", err)
		}
	})

	t.Run("cycle fails with session_ended", func(t *testing.T) {
		s1 := makeSess(201, "cyc1a", true)
		s2 := makeSess(202, "cyc2b", true)
		repo := &stubSuccessorRepo{
			stubSelfRequestRepo: stubSelfRequestRepo{
				sessions: map[string]domain.SessionDetail{"cyc1a": s1, "cyc2b": s2},
			},
			successors: map[int64]domain.SessionDetail{201: s2, 202: s1},
		}
		svc := NewService(nil, Stores{AgentResolution: repo}, nil, nil, nil)
		_, err := svc.resolveTarget(ctx, actor, "#cyc1a")
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeSessionEnded {
			t.Fatalf("err = %v, want session_ended refusal", err)
		}
	})
}

type stubRelayRepo struct {
	stubSuccessorRepo
	relay      domain.SessionDetail
	hadAddress bool
	live       []domain.SessionDetail
}

func (r *stubRelayRepo) ListLiveSessionsByAgent(context.Context, int64, int64) ([]domain.SessionDetail, error) {
	return r.live, nil
}

func (r *stubRelayRepo) ResolveRelayToWrite(_ context.Context, _, sessionID int64, _ string) (domain.SessionDetail, bool, bool, error) {
	return r.relay, sessionID != r.relay.ID, r.hadAddress, nil
}

func TestResolveTargetBySessionCodeReachesTheCurrentRelay(t *testing.T) {
	t.Parallel()
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 10, SessionID: 100}
	relayAt := func(id int64, agentName, code string) domain.SessionDetail {
		return domain.SessionDetail{Session: domain.Session{ID: id, AgentID: 20, Code: code}, AgentName: agentName, MachineName: "box-a", OwnerUserID: 1}
	}
	repo := &stubRelayRepo{relay: relayAt(202, "worker-gemini", "new2b")}
	repo.sessions = map[string]domain.SessionDetail{"old1a": relayAt(201, "worker", "old1a")}
	svc := NewService(nil, Stores{AgentResolution: repo}, nil, nil, nil)

	got, err := svc.resolveTarget(context.Background(), actor, "worker@box-a#old1a")
	if err != nil || got.sessionID == nil || *got.sessionID != 202 {
		t.Fatalf("predecessor still open: target %+v, %v, want session 202", got, err)
	}
	if got.redirect == nil || got.redirect.FromCode != "old1a" || got.redirect.ToCode != "new2b" {
		t.Fatalf("redirect = %+v", got.redirect)
	}
	var refusal *domain.Refusal
	if _, err := svc.resolveTarget(context.Background(), actor, "stranger@box-a#old1a"); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeUnknownSession {
		t.Fatalf("another agent: %v", err)
	}
	repo.hadAddress = true
	if _, err := svc.resolveTarget(context.Background(), actor, "earlier@box-a#old1a"); err != nil {
		t.Fatalf("an earlier relay of the lineage: %v", err)
	}
	endedAt := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	repo.relay.EndedAt = &endedAt
	repo.live = []domain.SessionDetail{repo.sessions["old1a"], relayAt(200, "worker", "older")}
	_, err = svc.resolveTarget(context.Background(), actor, "#old1a")
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeSessionEnded ||
		!strings.Contains(refusal.Error(), "worker-gemini@box-a#new2b has ended: worker@box-a#old1a handed over to it") {
		t.Fatalf("open named session, ended current relay: %v", err)
	}
	if strings.Contains(refusal.WhatToDo, "#old") || strings.Contains(refusal.WhatToDo, "pulse") {
		t.Fatalf("the hint sends back to a session that handed over: %q", refusal.WhatToDo)
	}
}
