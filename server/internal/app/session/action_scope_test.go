package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

type actionScopeSessionRepo struct {
	bindStubSessionRepo
	detail domain.SessionDetail
}

func (r *actionScopeSessionRepo) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return r.detail, nil
}

func (r *actionScopeSessionRepo) PatchSession(_ context.Context, _ int64, role *string, _ bool, _ time.Time) (domain.SessionDetail, error) {
	out := r.detail
	if role != nil {
		out.Role = *role
	}
	return out, nil
}

func (r *actionScopeSessionRepo) FindOpenTerminateAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (r *actionScopeSessionRepo) CloseSession(_ context.Context, _ int64, reason domain.SessionEndReason, now time.Time) (domain.SessionDetail, error) {
	out := r.detail
	out.EndedAt = &now
	out.EndReason = reason
	return out, nil
}

func assertSameSessionRefusal(t *testing.T, errAdmin, errOutsider error) {
	t.Helper()
	var refAdmin, refOutsider *domain.Refusal
	if !errors.As(errAdmin, &refAdmin) || !errors.As(errOutsider, &refOutsider) {
		t.Fatalf("expected *domain.Refusal for both, got admin=%v outsider=%v", errAdmin, errOutsider)
	}
	if refAdmin.HTTPStatus() != refOutsider.HTTPStatus() || refAdmin.Code != refOutsider.Code {
		t.Fatalf("non-owner platform admin (%d %s) differed from outsider (%d %s)",
			refAdmin.HTTPStatus(), refAdmin.Code, refOutsider.HTTPStatus(), refOutsider.Code)
	}
}

func TestSessionMutationsRejectNonOwnerPlatformAdminLikeOutsider(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	repo := &actionScopeSessionRepo{
		detail: domain.SessionDetail{
			Session:     domain.Session{ID: 55, AgentID: 1, Code: "s55aa"},
			MachineID:   10,
			OwnerUserID: 1,
		},
	}
	svc := NewService(bindStubTxManager{}, Stores{
		Lifecycle: repo, Bindings: repo, Queries: repo,
	}, nil, bindStubClock{now: now}, "test")

	outsider := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob"}
	adminOutsider := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob-admin", PlatformAdmin: true}
	ownerMachine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "box"}

	_, errOutsiderPatch := svc.PatchSession(context.Background(), outsider, 55, PatchSessionInput{HasRole: true, Role: "reviewer"})
	_, errAdminPatch := svc.PatchSession(context.Background(), adminOutsider, 55, PatchSessionInput{HasRole: true, Role: "reviewer"})
	assertSameSessionRefusal(t, errAdminPatch, errOutsiderPatch)

	_, errOutsiderClose := svc.CloseSession(context.Background(), outsider, 55, "stop")
	_, errAdminClose := svc.CloseSession(context.Background(), adminOutsider, 55, "stop")
	assertSameSessionRefusal(t, errAdminClose, errOutsiderClose)

	patched, err := svc.PatchSession(context.Background(), ownerMachine, 55, PatchSessionInput{HasRole: true, Role: "reviewer"})
	if err != nil || patched.Role != "reviewer" {
		t.Fatalf("owner machine PatchSession = (%+v, %v), want role reviewer", patched, err)
	}
	closed, err := svc.CloseSession(context.Background(), ownerMachine, 55, "done")
	if err != nil || closed.EndedAt == nil {
		t.Fatalf("owner machine CloseSession = (%+v, %v), want closed", closed, err)
	}
}

var _ sessionports.Queries = (*actionScopeSessionRepo)(nil)
