package handoff

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
)

// #2128: a failed read for the handoff lines must not abort the handoff.

const lineRequesterID = int64(777)

var errTxAborted = errors.New("current transaction is aborted")

type txLevelKey struct{}

type txLevel struct{ aborted bool }

// abortingTx behaves like PostgreSQL: a failed statement aborts the current
// transaction, unless it ran in a nested one, which is rolled back alone.
type abortingTx struct{ ports.TxManager }

func (m abortingTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	level := &txLevel{}
	return m.TxManager.WithinTx(context.WithValue(ctx, txLevelKey{}, level), func(txCtx context.Context) error {
		if err := fn(txCtx); err != nil {
			return err
		}
		if level.aborted {
			return errTxAborted
		}
		return nil
	})
}

// failedStatement fails a read and aborts the transaction it ran in, if any.
func failedStatement(ctx context.Context) error {
	if level, ok := ctx.Value(txLevelKey{}).(*txLevel); ok {
		level.aborted = true
	}
	return errStoreDown
}

type lineSessions struct {
	handoffports.SessionStore
	broken   bool
	brokenID int64
}

func (s lineSessions) GetSessionByID(ctx context.Context, id int64) (domain.SessionDetail, error) {
	if s.broken && id == s.brokenID {
		return domain.SessionDetail{}, failedStatement(ctx)
	}
	return s.SessionStore.GetSessionByID(ctx, id)
}

type lineInventory struct {
	handoffports.HandoffInventoryRepository
	broken bool
	// onceLaunched spares the reads that decide the launch.
	onceLaunched func() bool
}

func (r lineInventory) GetSessionHandoffMetadata(ctx context.Context, sessionID int64) (string, string, *int64, error) {
	if r.broken && ctx.Value(txLevelKey{}) != nil && (r.onceLaunched == nil || r.onceLaunched()) {
		return "", "", nil, failedStatement(ctx)
	}
	return r.HandoffInventoryRepository.GetSessionHandoffMetadata(ctx, sessionID)
}

type lineActions struct {
	handoffports.ActionRepository
	broken bool
}

func (r lineActions) GetActionByID(ctx context.Context, id int64) (domain.Action, error) {
	if r.broken && ctx.Value(txLevelKey{}) != nil {
		return domain.Action{}, failedStatement(ctx)
	}
	return r.ActionRepository.GetActionByID(ctx, id)
}

type lineStore struct {
	*hibernateWakeTestRepo
	lines [][]byte
}

func (r *lineStore) PostHandoffStageLines(_ context.Context, _ int64, _ string, data []byte, _ time.Time) ([]domain.HandoffTransferredThread, error) {
	r.lines = append(r.lines, data)
	return nil, nil
}

func (r *lineStore) UpdateHandoffNoteAndHibernate(_ context.Context, handoffID int64, note string, _ time.Time) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.State, h.HandoffNote = domain.HandoffStateHibernated, note
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

type lineRelay struct {
	handoffports.HandoffRelayRepository
	store *lineStore
}

func (r lineRelay) ReadSuccession(context.Context, int64, int64) (domain.Succession, error) {
	return domain.Succession{}, nil
}

func (r lineRelay) CompleteHandoffAttachment(_ context.Context, _, _, _, _ int64, _ string, data []byte, _ time.Time) (bool, []domain.HandoffTransferredThread, error) {
	r.store.lines = append(r.store.lines, data)
	return true, nil, nil
}

func newLineReadsHarness(t *testing.T, broken string) (*wakeTestHarness, *lineStore) {
	t.Helper()
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	store := &lineStore{hibernateWakeTestRepo: h.repo}
	h.svc.sessions = lineSessions{SessionStore: h.svc.sessions, broken: broken == "requester", brokenID: lineRequesterID}
	h.svc.stores.HandoffInventory = lineInventory{HandoffInventoryRepository: h.svc.stores.HandoffInventory, broken: broken == "metadata"}
	h.svc.stores.Actions = lineActions{ActionRepository: h.svc.stores.Actions, broken: broken == "action"}
	h.svc.stores.WarmHibernate = store
	h.svc.stores.HandoffRelay = lineRelay{HandoffRelayRepository: h.svc.stores.HandoffRelay, store: store}
	h.svc.tx = abortingTx{h.svc.tx}
	return h, store
}

func seedLineHandoff(t *testing.T, h *wakeTestHarness, state, trigger string) domain.Handoff {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"tool": "claude-code", "model": "claude-opus-5-5"})
	if err != nil {
		t.Fatal(err)
	}
	requester := lineRequesterID
	handoff := domain.Handoff{
		ID: 900, SessionID: h.sess.ID, AgentID: h.sess.AgentID, State: state, Parameters: raw,
		RequesterSessionID: &requester, RequesterHandle: "owner@odea", RequesterKind: domain.RequesterKindHuman, TriggerKind: trigger,
	}
	h.repo.handoffs[h.sess.ID] = handoff
	return handoff
}

func TestHandoffGoesThroughWhenALineReadFails(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	paths := map[string]func(*testing.T, *wakeTestHarness) error{
		"note deposit": func(t *testing.T, h *wakeTestHarness) error {
			seedLineHandoff(t, h, domain.HandoffStateNote, domain.HandoffTriggerManual)
			_, _, err := h.svc.DepositHandoffNote(h.ctx, owner, h.sess.ID, "Do this.")
			return err
		},
		"hibernation": func(t *testing.T, h *wakeTestHarness) error {
			seedLineHandoff(t, h, domain.HandoffStateNote, domain.HandoffTriggerHibernate)
			_, _, err := h.svc.DepositHandoffNote(h.ctx, owner, h.sess.ID, "Do this.")
			return err
		},
		"wake-up": func(t *testing.T, h *wakeTestHarness) error {
			if inventory, ok := h.svc.stores.HandoffInventory.(lineInventory); ok {
				inventory.onceLaunched = func() bool { return len(h.repo.createdActions) > 0 }
				h.svc.stores.HandoffInventory = inventory
			}
			seedLineHandoff(t, h, domain.HandoffStateHibernated, domain.HandoffTriggerHibernate)
			woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil)
			if err == nil && woken != 1 {
				t.Errorf("woken = %d, want 1", woken)
			}
			return err
		},
		"request with its note": func(_ *testing.T, h *wakeTestHarness) error {
			_, err := h.svc.RequestHandoff(h.ctx, owner, h.sess.ID, RequestHandoffInput{Reason: "relay", HandoffNote: "Do this."})
			return err
		},
		"successor attach": func(t *testing.T, h *wakeTestHarness) error {
			handoff := seedLineHandoff(t, h, domain.HandoffStateLaunch, domain.HandoffTriggerManual)
			actionID := int64(5)
			handoff.ActionID = &actionID
			h.repo.handoffs[h.sess.ID] = handoff
			successor := h.sess
			successor.ID, successor.Code = 602, "s602w"
			return h.svc.tx.WithinTx(h.ctx, func(txCtx context.Context) error {
				done, _, _, err := h.svc.CompleteHandoffInAttachTx(txCtx, domain.Action{ID: actionID}, successor, handoff.ID, h.now)
				if err == nil && !done {
					t.Error("the handoff was not completed")
				}
				return err
			})
		},
	}
	for name, run := range paths {
		for _, read := range []string{"requester", "metadata", "action"} {
			// An operator's request has no requester session to read.
			if read == "requester" && name == "request with its note" {
				continue
			}
			t.Run(name+": "+read, func(t *testing.T) {
				h, store := newLineReadsHarness(t, read)
				if err := run(t, h); err != nil {
					t.Fatalf("handoff aborted: %v", err)
				}
				if len(store.lines) == 0 {
					t.Fatal("no line posted")
				}
				if read == "requester" && (name == "note deposit" || name == "successor attach") && !bytes.Contains(store.lines[0], []byte("owner@odea")) {
					t.Errorf("the line does not keep the stored requester: %s", store.lines[0])
				}
			})
		}
	}
}

func TestLateSuccessorIsNotedWhenThePredecessorCannotBeRead(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	relay := &recordingRelay{HandoffRelayRepository: h.svc.stores.HandoffRelay}
	h.svc.stores.HandoffRelay = abandonedRelay{relay}
	h.svc.sessions = lineSessions{SessionStore: h.svc.sessions, broken: true, brokenID: h.sess.ID}
	h.svc.tx = abortingTx{h.svc.tx}
	handoff := domain.Handoff{ID: 900, SessionID: h.sess.ID, State: domain.HandoffStateAbandoned}
	successor := h.sess
	successor.ID = 602

	err := h.svc.tx.WithinTx(h.ctx, func(txCtx context.Context) error {
		return h.svc.noteLateSuccessorOnAbandoned(txCtx, handoff, successor, "dev#s601w", h.now)
	})
	if err != nil {
		t.Fatalf("attach aborted: %v", err)
	}
	if want := domain.HandoffLineLateSuccessor("dev#s601w", false); !slices.Contains(relay.lines, want) {
		t.Errorf("signal = %q, want %q", relay.lines, want)
	}
}

type abandonedRelay struct{ *recordingRelay }

func (abandonedRelay) SetAbandonedHandoffSuccessor(context.Context, int64, int64) error {
	return nil
}

type rankedRelay struct{ lineRelay }

func (rankedRelay) ReadSuccession(context.Context, int64, int64) (domain.Succession, error) {
	return domain.Succession{PredecessorRank: 6}, nil
}

func TestHandoffLineCountsTheRelayOnlyWhenTheCodeIsKept(t *testing.T) {
	for _, kept := range []bool{true, false} {
		harness, store := newLineReadsHarness(t, "")
		harness.svc.stores.HandoffRelay = rankedRelay{lineRelay{HandoffRelayRepository: harness.svc.stores.HandoffRelay, store: store}}
		handoff := seedLineHandoff(t, harness, domain.HandoffStateLaunch, domain.HandoffTriggerManual)
		actionID := int64(5)
		handoff.ActionID = &actionID
		harness.repo.handoffs[harness.sess.ID] = handoff
		successor := harness.sess
		successor.ID = 602
		if !kept {
			successor.Code = "s602w"
		}
		if err := harness.svc.tx.WithinTx(harness.ctx, func(txCtx context.Context) error {
			_, _, _, err := harness.svc.CompleteHandoffInAttachTx(txCtx, domain.Action{ID: actionID}, successor, handoff.ID, harness.now)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if said := strings.Contains(string(store.lines[len(store.lines)-1]), `"relay":7`); said != kept {
			t.Errorf("code kept %v: line %s", kept, store.lines[len(store.lines)-1])
		}
	}
}
