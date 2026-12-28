package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type unreadSpawnActions struct {
	workerports.ActionRepository
	err error
}

func (u unreadSpawnActions) FindSpawnActionForSession(context.Context, int64, int64, string) (domain.Action, error) {
	return domain.Action{}, u.err
}

func TestTerminationStopsWhenSpawnActionUnread(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	s := &Service{stores: Stores{Actions: unreadSpawnActions{err: down}}}
	ctx, now := context.Background(), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	if _, err := s.requestThreadlessTermination(ctx, workerports.ThreadlessSession{SessionID: 1}, "s1", now); !errors.Is(err, down) {
		t.Fatalf("threadless end: err = %v, want the read failure", err)
	}
	var act domain.Action
	var done bool
	if err := s.launchPendingHandoffEnd(ctx, workerports.PendingHandoffEnd{SessionID: 1}, now, &act, &done); !errors.Is(err, down) || done {
		t.Fatalf("handoff end: err = %v, done = %v, want the read failure", err, done)
	}
}
