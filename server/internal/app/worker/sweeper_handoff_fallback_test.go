package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type fakeHandoffLaunchRetrier struct {
	called     int
	lastID     int64
	lastAction int64
	lastCode   string
	handled    bool
	err        error
}

func (f *fakeHandoffLaunchRetrier) RetryRejectedHandoffLaunch(_ context.Context, handoffID, rejectedActionID int64, reasonCode, _ string) (bool, error) {
	f.called++
	f.lastID = handoffID
	f.lastAction = rejectedActionID
	f.lastCode = reasonCode
	return f.handled, f.err
}

func TestSweeperDelegatesRejectedHandoffToRetrierAndProtectsHibernate(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	actID := int64(42)

	t.Run("retrier handles rejected launch", func(t *testing.T) {
		t.Parallel()
		svc := NewService(nil, Stores{}, nil, nil, nil, nil, Config{})
		retrier := &fakeHandoffLaunchRetrier{handled: true}
		svc.SetHandoffLaunchRetrier(retrier)
		handoff := workerports.ActiveHandoff{
			ID:           9,
			State:        domain.HandoffStateLaunch,
			TriggerKind:  domain.HandoffTriggerAuto,
			ActionID:     &actID,
			ActionState:  domain.ActionStateRejected,
			ActionResult: []byte(`{"reason_code":"repository_needs_approval","detail":"unapproved"}`),
		}
		reason, _, _, skip, rescued := svc.activeHandoffAbandonDecision(context.Background(), handoff, now)
		if !skip || !rescued || reason != "" {
			t.Fatalf("got reason=%q skip=%v rescued=%v, want skip=true rescued=true", reason, skip, rescued)
		}
		if retrier.called != 1 || retrier.lastID != 9 || retrier.lastAction != 42 || retrier.lastCode != "repository_needs_approval" {
			t.Fatalf("unexpected retrier call: %+v", retrier)
		}
	})

	t.Run("transient error never abandons hibernate handoff", func(t *testing.T) {
		t.Parallel()
		svc := NewService(nil, Stores{}, nil, nil, nil, nil, Config{})
		retrier := &fakeHandoffLaunchRetrier{err: errors.New("db hiccup")}
		svc.SetHandoffLaunchRetrier(retrier)
		handoff := workerports.ActiveHandoff{
			ID:          10,
			State:       domain.HandoffStateLaunch,
			TriggerKind: domain.HandoffTriggerHibernate,
			ActionID:    &actID,
			ActionState: domain.ActionStateRejected,
		}
		reason, _, _, skip, rescued := svc.activeHandoffAbandonDecision(context.Background(), handoff, now)
		if !skip || rescued || reason != "" {
			t.Fatalf("hibernate handoff must be skipped on transient retrier error, got reason=%q skip=%v rescued=%v", reason, skip, rescued)
		}
	})

	t.Run("ErrUnavailable never abandons relay handoff", func(t *testing.T) {
		t.Parallel()
		svc := NewService(nil, Stores{}, nil, nil, nil, nil, Config{})
		retrier := &fakeHandoffLaunchRetrier{err: domain.ErrUnavailable}
		svc.SetHandoffLaunchRetrier(retrier)
		handoff := workerports.ActiveHandoff{
			ID:          11,
			State:       domain.HandoffStateLaunch,
			TriggerKind: domain.HandoffTriggerAuto,
			ActionID:    &actID,
			ActionState: domain.ActionStateRejected,
		}
		reason, _, _, skip, rescued := svc.activeHandoffAbandonDecision(context.Background(), handoff, now)
		if !skip || rescued || reason != "" {
			t.Fatalf("relay handoff must be skipped on ErrUnavailable, got reason=%q skip=%v rescued=%v", reason, skip, rescued)
		}
	})
}
