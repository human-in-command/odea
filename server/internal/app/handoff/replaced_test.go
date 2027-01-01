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
	h := newAutoQueueTestHarness(t, now)
	h.repo.replaced = map[int64]bool{102: true}
	h.svc.stores.Handoffs = replacedRelay{h.repo.hibernateWakeTestRepo}
	waiting := domain.Handoff{ID: 999, SessionID: 102, State: domain.HandoffStateNote, HandoffNote: "note"}
	h.repo.handoffs[102] = waiting

	launched, drop, err := h.svc.tryLaunchQueuedDepositedHandoff(h.ctx, 1, waiting, now)
	if err != nil || launched || !drop || len(h.repo.createdActions) != 0 {
		t.Fatalf("launched=%v drop=%v err=%v spawns=%d, want dropped", launched, drop, err, len(h.repo.createdActions))
	}
	if got := h.repo.handoffs[102].State; got != domain.HandoffStateAbandoned {
		t.Fatalf("handoff state = %q, want abandoned", got)
	}
}

func TestHibernatedReplacedSessionIsNotWoken(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high", func(stores *testStores, repo *hibernateWakeTestRepo) {
		stores.HandoffRelay = replacedRelay{repo}
	})
	h.seedHibernated(t, map[string]any{"tool": "claude-code", "level": "advanced", "depth": 1})

	woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	if err != nil || woken != 0 || len(h.repo.createdActions) != 0 {
		t.Fatalf("woken=%d err=%v spawns=%d, want nothing", woken, err, len(h.repo.createdActions))
	}
}
