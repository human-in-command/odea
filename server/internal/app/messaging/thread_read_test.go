package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type stubThreadReadRepo struct {
	meta messagingports.VisibleThreadMeta
	err  error
}

func (s *stubThreadReadRepo) LoadVisibleThread(_ context.Context, _, _ int64) (messagingports.VisibleThreadMeta, error) {
	return s.meta, s.err
}

func TestLoadVisibleThread(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))

	t.Run("returns thread metadata", func(t *testing.T) {
		svc := NewService(nil, Stores{ThreadRead: &stubThreadReadRepo{
			meta: messagingports.VisibleThreadMeta{ID: 5, Subject: "Test", State: "open"},
		}}, nil, nil, clk)
		got, err := svc.LoadVisibleThread(context.Background(), 1, 5)
		if err != nil || got.ID != 5 || got.Subject != "Test" {
			t.Fatalf("LoadVisibleThread() = (%+v, %v)", got, err)
		}
	})

	t.Run("maps ErrNotFound to CodeNotFound", func(t *testing.T) {
		svc := NewService(nil, Stores{ThreadRead: &stubThreadReadRepo{err: domain.ErrNotFound}}, nil, nil, clk)
		_, err := svc.LoadVisibleThread(context.Background(), 1, 5)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("LoadVisibleThread err = %v, want CodeNotFound", err)
		}
	})
}
