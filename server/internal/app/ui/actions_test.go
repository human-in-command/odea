package ui

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubUIActionsRepo struct {
	target        uiports.UIActionCloseTarget
	targetErr     error
	seenOK        bool
	seenErr       error
	gotSeenBy     string
	closeOK       bool
	closeErr      error
	gotCloseState domain.ActionState
	gotClosedBy   string
	openCards     []uiports.PermissionWaitCard
	threadCards   []uiports.PermissionWaitCard
}

func (s *stubUIActionsRepo) GetUIActionForClose(context.Context, int64, int64) (uiports.UIActionCloseTarget, error) {
	return s.target, s.targetErr
}
func (s *stubUIActionsRepo) MarkPermissionWaitActionSeen(_ context.Context, _ int64, closedBy string, _ time.Time) (bool, error) {
	s.gotSeenBy = closedBy
	return s.seenOK, s.seenErr
}
func (s *stubUIActionsRepo) CloseUIAction(_ context.Context, _ int64, state domain.ActionState, _ time.Time, closedBy string) (bool, error) {
	s.gotCloseState = state
	s.gotClosedBy = closedBy
	return s.closeOK, s.closeErr
}
func (s *stubUIActionsRepo) ListOpenPermissionWaitCards(context.Context, int64) ([]uiports.PermissionWaitCard, error) {
	return s.openCards, nil
}
func (s *stubUIActionsRepo) ListOwnedThreadOpenSessionsForPermissionWaits(context.Context, int64, int64) ([]uiports.PermissionWaitCard, error) {
	return s.threadCards, nil
}

func TestCloseUIAction(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7, UserLogin: "alice"}

	t.Run("rejects non-closable action type with 404", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{Actions: &stubUIActionsRepo{target: uiports.UIActionCloseTarget{Type: "odea/host.session.spawn", State: domain.ActionStateRequested}}}, ports.NewFakeClock(now), "test")
		_, err := svc.CloseUIAction(context.Background(), op, 10, "done")
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.HTTPStatus() != http.StatusNotFound || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("got err=%v, want 404 not_found", err)
		}
	})

	t.Run("marks permission wait seen while keeping requested state", func(t *testing.T) {
		t.Parallel()
		repo := &stubUIActionsRepo{
			target: uiports.UIActionCloseTarget{Type: domain.ActionTypePermissionWait, State: domain.ActionStateRequested},
			seenOK: true,
		}
		svc := NewService(Stores{Actions: repo}, ports.NewFakeClock(now), "test")
		res, err := svc.CloseUIAction(context.Background(), op, 10, "done")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Seen || res.State != domain.ActionStateRequested || repo.gotSeenBy != "alice" {
			t.Fatalf("unexpected result: %+v, seenBy=%q", res, repo.gotSeenBy)
		}
	})

	t.Run("closes compact action to cancelled", func(t *testing.T) {
		t.Parallel()
		repo := &stubUIActionsRepo{
			target:  uiports.UIActionCloseTarget{Type: domain.ActionTypeSessionCompact, State: domain.ActionStateRequested},
			closeOK: true,
		}
		svc := NewService(Stores{Actions: repo}, ports.NewFakeClock(now), "test")
		res, err := svc.CloseUIAction(context.Background(), op, 10, "cancelled")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Seen || res.State != domain.ActionStateCancelled || res.FinishedAt != now || repo.gotClosedBy != "alice" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})
}
