package session

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type sessionReadScopeStubRepo struct {
	sessionports.Queries
	byID       map[int64]domain.SessionDetail
	lastFilter domain.SessionFilter
	listCalled bool
}

func (r *sessionReadScopeStubRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if s, ok := r.byID[id]; ok {
		return s, nil
	}
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (r *sessionReadScopeStubRepo) ListActiveSessions(_ context.Context, filter domain.SessionFilter) ([]domain.SessionDetail, error) {
	r.listCalled = true
	r.lastFilter = filter
	var out []domain.SessionDetail
	for _, s := range r.byID {
		if filter.OwnerUserID == 0 || s.OwnerUserID == filter.OwnerUserID {
			out = append(out, s)
		}
	}
	return out, nil
}

func TestSessionReadsIgnorePlatformAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &sessionReadScopeStubRepo{
		byID: map[int64]domain.SessionDetail{
			10: {Session: domain.Session{ID: 10, Code: "own10"}, MachineID: 100, OwnerUserID: 1},
			20: {Session: domain.Session{ID: 20, Code: "oth20"}, MachineID: 200, OwnerUserID: 2},
		},
	}
	svc := NewService(nil, Stores{Queries: repo}, nil, nil, "test")

	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 1, PlatformAdmin: true}
	member := domain.Actor{Kind: domain.ActorOperator, UserID: 2, PlatformAdmin: false}

	if got, err := svc.GetSession(ctx, admin, 10); err != nil || got.ID != 10 {
		t.Fatalf("admin reading own session: got=%+v err=%v", got, err)
	}
	if got, err := svc.GetSession(ctx, member, 20); err != nil || got.ID != 20 {
		t.Fatalf("member reading own session: got=%+v err=%v", got, err)
	}

	for name, tc := range map[string]struct {
		actor domain.Actor
		sid   int64
	}{
		"admin reading foreign session":  {admin, 20},
		"member reading foreign session": {member, 10},
	} {
		_, err := svc.GetSession(ctx, tc.actor, tc.sid)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.HTTPStatus() != 404 || ref.Code != apiv3.CodeUnknownSession {
			t.Fatalf("%s: got %v, want 404 unknown_session", name, err)
		}
	}

	listed, err := svc.ListSessions(ctx, admin)
	if err != nil {
		t.Fatalf("ListSessions(admin): %v", err)
	}
	if repo.lastFilter.OwnerUserID != admin.UserID {
		t.Fatalf("ListSessions(admin) OwnerUserID = %d, want %d", repo.lastFilter.OwnerUserID, admin.UserID)
	}
	if len(listed) != 1 || listed[0].ID != 10 {
		t.Fatalf("ListSessions(admin) = %+v, want only session 10", listed)
	}

	repo.listCalled = false
	empty, err := svc.ListSessions(ctx, domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: 5})
	if err != nil || len(empty) != 0 || repo.listCalled {
		t.Fatalf("ListSessions(gateway) = (%+v, %v, called=%v), want empty without repo call", empty, err, repo.listCalled)
	}
}
