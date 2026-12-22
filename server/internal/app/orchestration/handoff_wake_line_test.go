package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// ListHibernatedHandoffIDsForSessionLine fails like the thread list does when
// the store is down, and lists nothing once the thread is closed.
func (r *failingList) ListHibernatedHandoffIDsForSessionLine(ctx context.Context, threadID, sessionID int64) ([]int64, error) {
	if r.down {
		return nil, domain.ReadFailed(errStoreDown)
	}
	if r.closed {
		return nil, nil
	}
	return r.hibernateWakeTestRepo.ListHibernatedHandoffIDsForSessionLine(ctx, threadID, sessionID)
}

// addSleeper puts session sessionID to sleep in a hibernated handoff.
func (h *wakeTestHarness) addSleeper(t *testing.T, sessionID, handoffID int64) {
	t.Helper()
	sess := h.sess
	sess.ID, sess.AgentID, sess.Code = sessionID, sessionID+10, fmt.Sprintf("s%d", sessionID)
	h.sessions.sessions[sessionID] = sess
	raw, err := json.Marshal(map[string]any{"tool": "claude-code", "model": "claude-sonnet-5-5", "level": "advanced", "depth": 1})
	if err != nil {
		t.Fatal(err)
	}
	h.repo.handoffs[sessionID] = domain.Handoff{
		ID: handoffID, SessionID: sessionID, AgentID: sess.AgentID, State: domain.HandoffStateHibernated,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Parameters: raw,
		HandoffNote: "Resume cleanly.", Reason: "warm hibernate", TriggerKind: domain.HandoffTriggerHibernate,
	}
}

// lineWakeEnv: session 601 asked a card and relayed to 602, which sleeps; 603
// sleeps too, in the same thread, outside that line. The line list fails.
func lineWakeEnv(t *testing.T) (*wakeTestHarness, *failingList) {
	t.Helper()
	h := newWakeTestHarness(t, "claude-sonnet-5-5", "medium")
	h.setQuotas(85.0, 10.0)
	h.repo.successors = map[int64]int64{601: 602}
	h.addSleeper(t, 602, 902)
	h.addSleeper(t, 603, 903)
	list := &failingList{hibernateWakeTestRepo: h.repo, down: true}
	h.svc.stores.WarmHibernate, h.svc.stores.HandoffCore = list, list
	return h, list
}

func TestFailedLineWakeIsRetriedForItsLineOnly(t *testing.T) {
	h, list := lineWakeEnv(t)
	woken, err := h.svc.WakeHibernatedLineOfSession(h.ctx, 77, 601)
	assertUnavailable(t, err)
	if woken != 0 || len(h.repo.createdActions) != 0 {
		t.Fatalf("woken %d, actions %d, want none on a failed read", woken, len(h.repo.createdActions))
	}
	if _, ok := h.svc.deferred.entries[lineWakeKey(77, 601)]; !ok {
		t.Fatalf("the failed line is not kept under its lineage: %v", h.svc.deferred.entries)
	}

	list.down = false
	if n := retryAt(t, h.svc, h.now.Add(time.Minute)); n != 1 {
		t.Fatalf("settled %d, want 1", n)
	}
	if len(h.repo.createdActions) != 1 {
		t.Fatalf("launches %d, want one: the relayed successor", len(h.repo.createdActions))
	}
	if got := h.lastSpawnParams(t)["predecessor_session_id"]; got != float64(602) {
		t.Fatalf("spawned from %v, want the successor 602", got)
	}
	if got := h.repo.handoffs[603].State; got != domain.HandoffStateHibernated {
		t.Fatalf("session 603 outside the line = %q, want still hibernated", got)
	}
	if len(h.svc.deferred.entries) != 0 {
		t.Fatalf("entries left after the retry: %d", len(h.svc.deferred.entries))
	}
}

func TestLineThreadClosedBeforeRetryWakesNothing(t *testing.T) {
	h, list := lineWakeEnv(t)
	_, err := h.svc.WakeHibernatedLineOfSession(h.ctx, 77, 601)
	assertUnavailable(t, err)

	list.down, list.closed = false, true
	retryAt(t, h.svc, h.now.Add(time.Minute))
	if len(h.repo.createdActions) != 0 || len(h.svc.deferred.entries) != 0 {
		t.Fatalf("launches %d, entries %d", len(h.repo.createdActions), len(h.svc.deferred.entries))
	}
}
