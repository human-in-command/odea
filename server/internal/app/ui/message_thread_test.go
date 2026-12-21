package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type stubUIMessageThreadRepo struct {
	msgThreadID  int64
	msgErr       error
	deckThreadID int64
	deckErr      error
}

func (s *stubUIMessageThreadRepo) ResolveVisibleMessageThread(_ context.Context, _, _ int64) (int64, error) {
	return s.msgThreadID, s.msgErr
}

func (s *stubUIMessageThreadRepo) ResolveVisibleDeckThread(_ context.Context, _, _ int64) (int64, error) {
	return s.deckThreadID, s.deckErr
}

func TestResolveUIMessageThread(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	sess := domain.Actor{Kind: domain.ActorSession, SessionID: 1, AgentID: 2}

	t.Run("requires authenticated operator", func(t *testing.T) {
		svc := NewService(Stores{MessageThread: &stubUIMessageThreadRepo{}}, clk, "test")
		if _, err := svc.ResolveUIMessageThread(context.Background(), sess, 10); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("got err=%v, want ErrForbidden", err)
		}
		if _, err := svc.ResolveUIDeckThread(context.Background(), domain.Actor{}, 10); !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatalf("got err=%v, want ErrUnauthorized", err)
		}
	})

	t.Run("returns thread id when visible", func(t *testing.T) {
		svc := NewService(Stores{MessageThread: &stubUIMessageThreadRepo{msgThreadID: 42, deckThreadID: 99}}, clk, "test")
		gotMsg, err := svc.ResolveUIMessageThread(context.Background(), op, 100)
		if err != nil || gotMsg != 42 {
			t.Fatalf("ResolveUIMessageThread() = (%d, %v), want (42, nil)", gotMsg, err)
		}
		gotDeck, err := svc.ResolveUIDeckThread(context.Background(), op, 200)
		if err != nil || gotDeck != 99 {
			t.Fatalf("ResolveUIDeckThread() = (%d, %v), want (99, nil)", gotDeck, err)
		}
	})

	t.Run("maps not found to domain.NotFound", func(t *testing.T) {
		svc := NewService(Stores{MessageThread: &stubUIMessageThreadRepo{msgErr: domain.ErrNotFound, deckErr: domain.ErrNotFound}}, clk, "test")
		_, err := svc.ResolveUIMessageThread(context.Background(), op, 100)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("ResolveUIMessageThread err = %v, want CodeNotFound", err)
		}
		_, err = svc.ResolveUIDeckThread(context.Background(), op, 200)
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotFound {
			t.Fatalf("ResolveUIDeckThread err = %v, want CodeNotFound", err)
		}
	})
}
