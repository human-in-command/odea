package runtime

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
)

var errUnread = errors.New("store down")

type unreadStores struct{}

func (unreadStores) FindSpawnActionForSession(context.Context, int64, int64, string) (domain.Action, error) {
	return domain.Action{}, errUnread
}

func (unreadStores) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, errUnread
}

func TestReadFailureIsNotAnAnswer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	sess := domain.SessionDetail{Session: domain.Session{ID: 7}}
	agent := domain.Actor{Kind: domain.ActorSession, SessionID: 3}
	tests := []struct {
		name string
		call func(*Service) error
	}{
		{"delivery thread", func(s *Service) error {
			_, err := s.resolveDeliveryThreadID(ctx, agent, sess, 0)
			return err
		}},
		{"permission request", func(s *Service) error {
			_, err := s.closeDuePermissionRequest(ctx, domain.PermissionRequest{State: "open"})
			return err
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			svc := &Service{
				stores:   Stores{SpawnActions: unreadStores{}},
				sessions: unreadStores{},
				clock:    &stubClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)},
			}
			if err := test.call(svc); !errors.Is(err, errUnread) {
				t.Fatalf("err = %v, want the read failure", err)
			}
		})
	}
}
