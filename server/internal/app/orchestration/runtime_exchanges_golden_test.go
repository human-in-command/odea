package orchestration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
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

func TestSessionCapabilitiesGolden(t *testing.T) {
	for _, c := range []struct {
		name, present, missing string
		kinds                  map[string]string
		want                   string
	}{
		{"nested", `{"b":{"z":1,"a":[2.5,null]},"a":true}`, `{"c":"why"}`, map[string]string{"c": "unsupported", "d": "?"}, `{"missing":{"c":"why"},"missing_kinds":{"c":"unsupported"},"present":{"a":true,"b":{"a":[2.5,null],"z":1}},"version":"2.1"}`},
		{"present only", `{"a":{}}`, `null`, nil, `{"missing":null,"present":{"a":{}},"version":"2.1"}`},
		{"empty", `{}`, `{}`, nil, ""},
	} {
		var it ConnectorSessionMetricInput
		if err := json.Unmarshal([]byte(c.present), &it.Present); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.missing), &it.Missing); err != nil {
			t.Fatal(err)
		}
		if got := string(marshalSessionCapabilities(it.Present, it.Missing, c.kinds, "2.1")); got != c.want {
			t.Errorf("%s: capabilities changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}

type auditRecorder struct {
	orchestrationports.PermissionRepository
	details []string
	request domain.PermissionRequest
}

func (r *auditRecorder) RecordAuditLog(_ context.Context, e domain.AuditLogEntry) error {
	r.details = append(r.details, string(e.Details))
	return nil
}

func (r *auditRecorder) GetPermissionOwner(context.Context, string) (int64, error) {
	return 1, nil
}

func (r *auditRecorder) ClosePermissionRequest(context.Context, string, int64, string, string, time.Time) (bool, error) {
	return true, nil
}

func (r *auditRecorder) DecidePermissionRequest(context.Context, string, string, string, string, string, time.Time) (domain.PermissionRequest, error) {
	return r.request, nil
}

func (r *auditRecorder) GetPermissionRequest(context.Context, string) (domain.PermissionRequest, error) {
	return r.request, nil
}

type openRequests struct {
	orchestrationports.PermissionRequestLifecycleRepository
	requests []domain.PermissionRequest
}

func (r *openRequests) ListOpenPermissionRequestsForSession(context.Context, int64) ([]domain.PermissionRequest, error) {
	return r.requests, nil
}

func TestPermissionAuditDetailsGolden(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	pr := domain.PermissionRequest{ID: 3, RequestID: "req-1", SessionID: h.sess.ID, MachineID: 10, Tool: "Bash",
		InputSHA256: "abc", State: "open", ExpiresOn: h.now.Add(-time.Minute)}
	rec := &auditRecorder{request: pr}
	h.svc.stores.Permissions = rec
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10}

	h.svc.recordPermissionRefusal(h.ctx, owner, pr, "allow", "def", h.now, "expired", true)
	if _, err := h.svc.decidePermissionInTx(h.ctx, owner, pr, "denied", "deny", "", "abc", h.now); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.DeleteConnectorPermission(h.ctx, machine, "req-1", " Withdrawn "); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.closeDuePermissionRequest(h.ctx, pr); err != nil {
		t.Fatal(err)
	}
	h.svc.stores.PermissionLifecycle = &openRequests{requests: []domain.PermissionRequest{pr}}
	since := h.now
	if _, err := h.svc.closeAnsweredPermissionRequests(h.ctx, h.sess.ID, &since, h.now); err != nil {
		t.Fatal(err)
	}
	want := []string{`{"decision":"allow","input_sha256":"abc","input_sha256_seen":"def","refusal":"expired","request_id":"req-1","session_id":601,"tool":"Bash"}`, `{"by":"server","request_id":"req-1","state":"expired"}`, `{"decision":"deny","input_sha256":"abc","input_sha256_seen":"abc","reason":"","request_id":"req-1","session_id":601,"state":"denied","tool":"Bash"}`, `{"by":"connector","reason":"withdrawn","request_id":"req-1","state":"cancelled"}`, `{"by":"odea","reason":"expired","request_id":"req-1","state":"expired"}`, `{"by":"activity","request_id":"req-1","state":"answered_elsewhere"}`}
	if len(rec.details) != len(want) {
		t.Fatalf("audit lines = %d %v, want %d", len(rec.details), rec.details, len(want))
	}
	for i := range want {
		if rec.details[i] != want[i] {
			t.Errorf("audit %d changed:\n got  %s\n want %s", i, rec.details[i], want[i])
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
