package handoff

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

// The golden bytes of the parameters a handoff stores and of the launch of its
// successor, fixed on what the untyped maps wrote (#1778): a field that is
// always there stays there when empty, an optional one stays absent.

// withoutInstruction replaces the instruction, a long text of its own, so the
// rest of the parameters is compared byte for byte.
func withoutInstruction(t *testing.T, raw []byte) string {
	t.Helper()
	var p struct {
		Instruction string `json:"instruction"`
	}
	if err := json.Unmarshal(raw, &p); err != nil || p.Instruction == "" {
		t.Fatalf("no instruction in %s (%v)", raw, err)
	}
	encoded, err := json.Marshal(p.Instruction)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(raw), string(encoded), `"…"`, 1)
}

func (h *wakeTestHarness) lastSpawnBytes(t *testing.T) string {
	t.Helper()
	if len(h.repo.createdActions) == 0 {
		t.Fatal("expected a spawn action to be created")
	}
	return withoutInstruction(t, h.repo.createdActions[len(h.repo.createdActions)-1].Parameters)
}

func storedHandoffSetup() map[string]any {
	return map[string]any{
		"tool": "claude-code", "model": "claude-opus-5-5", "reasoning": "high", "level": "expert",
		"approved_by": 4, "thread_id": 77, "isolation": "worktree", "fallback_credit": true,
		"level_fallback": map[string]any{"requested": "max", "obtained": "expert", "reason": "no credit"},
	}
}

func assertGolden(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("parameters changed:\n got  %s\n want %s", got, want)
	}
}

func TestHandoffParamsGoldenWake(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	h.seedHibernated(t, storedHandoffSetup())
	if woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil); err != nil || woken != 1 {
		t.Fatalf("woken = %d, %v", woken, err)
	}
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","approved_by":4,"brief":"Resume cleanly.","choice":"odea","cwd":"","fallback_credit":true,"folder":"","handoff_id":900,"handoff_note_len":15,"instruction":"…","isolation":"worktree","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"model":"claude-opus-5-6","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","thread_id":77,"tool":"claude-code","tool_account_id":10}`)
}

func TestHandoffParamsGoldenWakeBare(t *testing.T) {
	h := newWakeTestHarness(t, "", "")
	h.seedHibernated(t, map[string]any{})
	if woken, err := h.svc.WakeHibernatedHandoffsForThread(h.ctx, 77, nil); err != nil || woken != 1 {
		t.Fatalf("woken = %d, %v", woken, err)
	}
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","brief":"Resume cleanly.","choice":"odea","cwd":"","folder":"","handoff_id":900,"handoff_note_len":15,"instruction":"…","level":"standard","machine":"devbox","machine_id":10,"model":"claude-haiku-5-5","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","thread_id":77,"tool":"claude-code","tool_account_id":10}`)
}

func TestHandoffParamsGoldenRequestWithNote(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	res, err := h.svc.RequestHandoff(h.ctx, owner, h.sess.ID, RequestHandoffInput{Reason: "relay", HandoffNote: "Do this.", Confirm: true})
	if err != nil {
		t.Fatalf("RequestHandoff: %v", err)
	}
	assertGolden(t, string(res.Parameters), `{"choice":"odea","confirm":true,"depth":1,"model":"claude-opus-5-6","provider":"anthropic","reasoning":"high","tool":"claude-code","tool_account_id":10,"tool_changed":false}`)
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","brief":"Do this.","choice":"odea","cwd":"","folder":"","handoff_id":1,"instruction":"…","machine":"devbox","machine_id":10,"model":"claude-opus-5-6","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","tool":"claude-code","tool_account_id":10}`)
}

func TestHandoffParamsGoldenDeposit(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	params, err := json.Marshal(storedHandoffSetup())
	if err != nil {
		t.Fatal(err)
	}
	h.repo.handoffs[h.sess.ID] = domain.Handoff{ID: 7, SessionID: h.sess.ID, AgentID: h.sess.AgentID, State: domain.HandoffStateNote,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Parameters: params,
		Reason: "relay", TriggerKind: domain.HandoffTriggerManual}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	if _, _, err := h.svc.DepositHandoffNote(h.ctx, owner, h.sess.ID, "Do this."); err != nil {
		t.Fatalf("DepositHandoffNote: %v", err)
	}
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","approved_by":4,"brief":"Do this.","cwd":"","fallback_credit":true,"folder":"","handoff_id":7,"handoff_note_len":8,"instruction":"…","isolation":"worktree","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"model":"claude-opus-5-5","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","thread_id":77,"tool":"claude-code","tool_account_id":10}`)
}

func TestHandoffParamsGoldenRescue(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	params, err := json.Marshal(storedHandoffSetup())
	if err != nil {
		t.Fatal(err)
	}
	h.repo.handoffs[h.sess.ID] = domain.Handoff{ID: 7, SessionID: h.sess.ID, AgentID: h.sess.AgentID, State: domain.HandoffStateNote,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Parameters: params,
		Reason: "relay", TriggerKind: domain.HandoffTriggerManual, DueAt: &h.now}
	if rescued, err := h.svc.RescueExpiredHandoff(h.ctx, 7); err != nil || !rescued {
		t.Fatalf("rescued = %v, %v", rescued, err)
	}
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","approved_by":4,"brief":"Odea emergency relaunch: the predecessor did not deposit a handoff note before the deadline.","cwd":"","folder":"","handoff_id":7,"handoff_note_len":92,"instruction":"…","isolation":"worktree","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"model":"claude-opus-5-5","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","thread_id":77,"tool":"claude-code","tool_account_id":10}`)
}

// A handoff stored by 1.1.0 and launched by this server gives the same launch.
func TestStoredHandoffOf110Golden(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	h.repo.handoffs[h.sess.ID] = domain.Handoff{ID: 7, SessionID: h.sess.ID, AgentID: h.sess.AgentID, State: domain.HandoffStateNote,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "owner@odea", Reason: "relay", TriggerKind: domain.HandoffTriggerManual,
		Parameters: []byte(`{"tool": "claude-code", "depth": 1, "level": "expert", "model": "claude-opus-5-5", "choice": "odea", "confirm": true, "provider": "anthropic", "isolation": "", "reasoning": "high", "thread_id": 77, "approved_by": 4, "tool_changed": false, "level_fallback": {"reason": "no credit", "obtained": "expert", "requested": "max"}, "tool_account_id": 10}`)}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	if _, _, err := h.svc.DepositHandoffNote(h.ctx, owner, h.sess.ID, "Do this."); err != nil {
		t.Fatalf("DepositHandoffNote: %v", err)
	}
	assertGolden(t, h.lastSpawnBytes(t), `{"account_label":"Claude","account_type":"subscription","approved_by":4,"brief":"Do this.","choice":"odea","cwd":"","folder":"","handoff_id":7,"handoff_note_len":8,"instruction":"…","level":"expert","level_fallback":{"requested":"max","obtained":"expert","reason":"no credit"},"machine":"devbox","machine_id":10,"model":"claude-opus-5-5","name":"dev","predecessor_id":601,"predecessor_session_id":601,"provider":"anthropic","reasoning":"high","repo":"","repository":"","role":"","thread_id":77,"tool":"claude-code","tool_account_id":10}`)
}
