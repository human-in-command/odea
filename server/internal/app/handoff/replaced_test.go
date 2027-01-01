package handoff

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type replacedRelay struct {
	*hibernateWakeTestRepo
}

func (r replacedRelay) GetSessionAutoHandoffGuard(context.Context, int64) (domain.AutoHandoffGuard, error) {
	return domain.AutoHandoffGuard{Replaced: true}, nil
}

func (r replacedRelay) AbandonHandoff(_ context.Context, handoffID int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (bool, error) {
	for sessionID, handoff := range r.handoffs {
		if handoff.ID == handoffID {
			handoff.State = domain.HandoffStateAbandoned
			r.handoffs[sessionID] = handoff
		}
	}
	return true, nil
}

func TestQueuedDepositedHandoffOfReplacedSessionIsAbandoned(t *testing.T) {
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC)
	harness := newAutoQueueTestHarness(t, now)
	harness.repo.replaced = map[int64]bool{102: true}
	harness.svc.stores.Handoffs = replacedRelay{harness.repo.hibernateWakeTestRepo}
	waiting := domain.Handoff{ID: 999, SessionID: 102, State: domain.HandoffStateNote, HandoffNote: "note"}
	harness.repo.handoffs[102] = waiting

	launched, drop, err := harness.svc.tryLaunchQueuedDepositedHandoff(harness.ctx, 1, waiting, now)
	if err != nil || launched || !drop || len(harness.repo.createdActions) != 0 {
		t.Fatalf("launched=%v drop=%v err=%v spawns=%d, want dropped", launched, drop, err, len(harness.repo.createdActions))
	}
	if got := harness.repo.handoffs[102].State; got != domain.HandoffStateAbandoned {
		t.Fatalf("handoff state = %q, want abandoned", got)
	}
}

func TestHibernatedReplacedSessionIsNotWoken(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-opus-5-5", "high", func(stores *testStores, repo *hibernateWakeTestRepo) {
		stores.HandoffRelay = replacedRelay{repo}
	})
	harness.seedHibernated(t, map[string]any{"tool": "claude-code", "level": "advanced", "depth": 1})

	woken, err := harness.svc.WakeHibernatedHandoffsForThread(harness.ctx, 77, nil)
	if err != nil || woken != 0 || len(harness.repo.createdActions) != 0 {
		t.Fatalf("woken=%d err=%v spawns=%d, want nothing", woken, err, len(harness.repo.createdActions))
	}
}
