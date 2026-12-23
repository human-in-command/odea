package orchestration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type inTxKey struct{}

// markingTx marks the context of what runs inside a transaction.
type markingTx struct{ ports.TxManager }

func (m markingTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return m.TxManager.WithinTx(context.WithValue(ctx, inTxKey{}, true), fn)
}

// failingInventory fails every read, and notes a read made inside a transaction:
// PostgreSQL would then refuse the rest of the handoff.
type failingInventory struct {
	orchestrationports.HandoffInventoryRepository
	insideTx int
}

func (r *failingInventory) BuildSessionThreadInventory(ctx context.Context, _, _ int64, _ time.Time) ([]domain.HandoffThreadInventory, error) {
	if ctx.Value(inTxKey{}) != nil {
		r.insideTx++
	}
	return nil, errors.New("boom")
}

func (r *failingInventory) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, error) {
	return nil, errors.New("boom")
}

func TestWakeGoesThroughWhenTheBriefCannotBeRead(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	h.seedHibernated(t, map[string]any{"tool": "claude-code", "model": "claude-opus-5-5"})
	inventory := &failingInventory{HandoffInventoryRepository: h.svc.stores.HandoffInventory}
	h.svc.stores.HandoffInventory = inventory
	h.svc.tx = markingTx{h.svc.tx}

	woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
	if err != nil || woken != 1 {
		t.Fatalf("woken = %d, %v", woken, err)
	}
	instruction, _ := h.lastSpawnParams(t)["instruction"].(string)
	for _, want := range []string{"threads at handoff could not be read", "`odea pulse`"} {
		if !strings.Contains(instruction, want) {
			t.Errorf("missing %q in:\n%s", want, instruction)
		}
	}
	if inventory.insideTx != 0 {
		t.Errorf("%d reads of the brief ran inside the transaction", inventory.insideTx)
	}
}

func TestHandoffWithItsNoteGoesThroughWhenTheBriefCannotBeRead(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	inventory := &failingInventory{HandoffInventoryRepository: h.svc.stores.HandoffInventory}
	h.svc.stores.HandoffInventory = inventory
	h.svc.tx = markingTx{h.svc.tx}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	if _, err := h.svc.RequestHandoff(h.ctx, owner, h.sess.ID, RequestHandoffInput{Reason: "relay", HandoffNote: "Do this."}); err != nil {
		t.Fatalf("RequestHandoff: %v", err)
	}
	instruction, _ := h.lastSpawnParams(t)["instruction"].(string)
	if !strings.Contains(instruction, "threads at handoff could not be read") {
		t.Errorf("the brief does not name the missing part:\n%s", instruction)
	}
	if inventory.insideTx != 0 {
		t.Errorf("%d reads of the brief ran inside the transaction", inventory.insideTx)
	}
}

func TestHandoffAskingForANoteGoesThroughWhenTheThreadsCannotBeRead(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	inventory := &failingInventory{HandoffInventoryRepository: h.svc.stores.HandoffInventory}
	h.svc.stores.HandoffInventory = inventory
	relay := &recordingRelay{HandoffRelayRepository: h.svc.stores.HandoffRelay}
	h.svc.stores.HandoffRelay = relay
	h.svc.tx = markingTx{h.svc.tx}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	if _, err := h.svc.RequestHandoff(h.ctx, owner, h.sess.ID, RequestHandoffInput{Reason: "relay"}); err != nil {
		t.Fatalf("RequestHandoff: %v", err)
	}
	if !slices.Contains(relay.lines, domain.HandoffLineThreadsUnread) {
		t.Errorf("the outgoing session is not told: %q", relay.lines)
	}
	if inventory.insideTx != 0 {
		t.Errorf("%d reads of the threads ran inside the transaction", inventory.insideTx)
	}
}

// recordingRelay keeps the breadcrumbs sent to sessions.
type recordingRelay struct {
	orchestrationports.HandoffRelayRepository
	lines []string
}

func (r *recordingRelay) InsertSessionBreadcrumb(ctx context.Context, agentID int64, sessionID *int64, kind, line string, now time.Time) (int64, error) {
	r.lines = append(r.lines, line)
	return r.HandoffRelayRepository.InsertSessionBreadcrumb(ctx, agentID, sessionID, kind, line, now)
}
