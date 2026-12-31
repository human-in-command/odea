package orchestration

import (
	"testing"

	"odea/server/internal/domain"
)

// The golden bytes of what the runtime writes for the connector, the audit log
// and the sessions, fixed on what the untyped maps wrote (#1791).

func TestLaunchTerminationParamsGolden(t *testing.T) {
	for _, c := range []struct{ name, params, result, want string }{
		{"declared", `{"machine_id":10,"tool":" claude-code "}`, `{"job":" j1 ","session_key":"k1"}`, `{"job":"j1","launch":42,"launch_action_id":42,"machine_id":10,"mode":"launch","reason":"stop it","session_key":"k1","tool":"claude-code","without_session":true}`},
		{"bare", "", "", `{"launch":42,"launch_action_id":42,"machine_id":0,"mode":"launch","reason":"stop it","tool":"","without_session":true}`},
		{"other types", `{"machine_id":"10","tool":4}`, `{"job":5,"session_key":"k2"}`, `{"launch":42,"launch_action_id":42,"machine_id":0,"mode":"launch","reason":"stop it","session_key":"k2","tool":"","without_session":true}`},
	} {
		act := domain.Action{ID: 42, Parameters: []byte(c.params), Result: []byte(c.result)}
		_, got := launchTerminationParams(act, 0, " stop it ")
		if string(got) != c.want {
			t.Errorf("%s: parameters changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}

func TestAgoraOnlyTerminateGolden(t *testing.T) {
	for _, c := range []struct{ name, comment, params, result string }{
		{"comment", " bye ", `{"comment":"bye","end_reason":"stop_requested","mode":"agora_seul","reason":"no process","session_id":7}`, `{"detail":"no process","mode":"agora_seul","status":"done"}`},
		{"no comment", "", `{"end_reason":"stop_requested","mode":"agora_seul","reason":"no process","session_id":7}`, `{"detail":"no process","mode":"agora_seul","status":"done"}`},
	} {
		params, result, err := agoraOnlyTerminatePayloads("no process", 7, c.comment, "stop_requested")
		if err != nil {
			t.Fatal(err)
		}
		if string(params) != c.params {
			t.Errorf("%s: parameters changed:\n got  %s\n want %s", c.name, params, c.params)
		}
		if string(result) != c.result {
			t.Errorf("%s: result changed:\n got  %s\n want %s", c.name, result, c.result)
		}
	}
}

func TestSessionEffortParamsGolden(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	h.repo.installations[0].Capabilities = []byte(`{"present":{"odea/session.effort.set":{"via":"cli"}}}`)
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	act, err := h.svc.SetSessionEffort(h.ctx, owner, h.sess.ID, "low")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(act.Parameters), `{"machine_id":10,"reasoning":"low","session_id":601,"session_key":"","tool":"claude-code"}`; got != want {
		t.Errorf("parameters changed:\n got  %s\n want %s", got, want)
	}
}
