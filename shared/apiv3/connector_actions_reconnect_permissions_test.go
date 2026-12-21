package apiv3

import (
	"encoding/json"
	"testing"
)

func TestBatch1BClosedLists(t *testing.T) {
	t.Parallel()

	for _, k := range AllRequesterKinds() {
		if !k.Valid() {
			t.Fatalf("RequesterKind(%q).Valid() = false", k)
		}
	}
	if RequesterKind("system").Valid() {
		t.Fatal("RequesterKind(system).Valid() = true, want false")
	}

	for _, s := range AllActionStates() {
		if !s.Valid() {
			t.Fatalf("ActionState(%q).Valid() = false", s)
		}
	}
	if ActionState("pending").Valid() {
		t.Fatal("ActionState(pending).Valid() = true, want false")
	}

	for _, m := range AllDeckAccessModes() {
		if !m.Valid() {
			t.Fatalf("DeckAccessMode(%q).Valid() = false", m)
		}
	}
	if DeckAccessMode("write").Valid() {
		t.Fatal("DeckAccessMode(write).Valid() = true, want false")
	}

	for _, s := range AllReconnectSteps() {
		if !s.Valid() {
			t.Fatalf("ReconnectStep(%q).Valid() = false", s)
		}
	}
	if ReconnectStep("pending").Valid() {
		t.Fatal("ReconnectStep(pending).Valid() = true, want false")
	}

	for _, s := range AllPermissionRequestStates() {
		if !s.Valid() {
			t.Fatalf("PermissionRequestState(%q).Valid() = false", s)
		}
	}
	if PermissionRequestState("closed").Valid() {
		t.Fatal("PermissionRequestState(closed).Valid() = true, want false")
	}

	for _, d := range AllPermissionDecisions() {
		if !d.Valid() {
			t.Fatalf("PermissionDecision(%q).Valid() = false", d)
		}
	}
	if PermissionDecision("skip").Valid() {
		t.Fatal("PermissionDecision(skip).Valid() = true, want false")
	}
}

func TestBatch1BResponseRoundTripAndExtraFields(t *testing.T) {
	t.Parallel()

	t.Run("connector_actions_and_result", func(t *testing.T) {
		raw := []byte(`{
			"actions":[{
				"id":42,
				"type":"odea/host.session.spawn",
				"target_session_id":null,
				"target_installation_id":7,
				"target_tool_account_id":null,
				"requester_kind":"future_kind",
				"requester_handle":"alice@sentinel",
				"origin_thread_id":99,
				"depth":1,
				"state":"future_state",
				"parameters":{"tool":"claude-code","folder":"/repo"},
				"result":null,
				"requested_at":"2026-12-20T10:00:00Z",
				"finished_at":null,
				"thread_id":99,
				"tool":"claude-code",
				"attached_docs":[{"id":12,"title":"Brief","access_mode":"read"}],
				"task_contract":{"output_schema":{"type":"object","required":["ok"]}}
			}],
			"items":[],
			"server_time":"2026-12-20T10:00:01Z",
			"configuration":"5",
			"served_version":"0.1.94",
			"extra_field":{"nested":true}
		}`)
		var got ConnectorActionsResponse
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal actions: %v", err)
		}
		if len(got.Actions) != 1 || got.Actions[0].ID != 42 || got.Actions[0].RequesterKind != RequesterKind("future_kind") || got.Actions[0].State != ActionState("future_state") {
			t.Fatalf("unexpected actions: %+v", got.Actions)
		}
		if got.Configuration == nil || *got.Configuration != "5" || got.ServedVersion == nil || *got.ServedVersion != "0.1.94" {
			t.Fatalf("unexpected metadata: %+v", got)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Fatalf("marshal actions: %v", err)
		}

		resRaw := []byte(`{"action":{"id":42,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":7,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@m","origin_thread_id":99,"depth":0,"state":"done","parameters":{},"result":{"status":"done"},"requested_at":"2026-12-20T10:00:00Z","finished_at":"2026-12-20T10:00:05Z"},"extra":1}`)
		var res ConnectorActionResultResponse
		if err := json.Unmarshal(resRaw, &res); err != nil {
			t.Fatalf("unmarshal action result: %v", err)
		}
		if res.Action.ID != 42 || res.Action.State != ActionStateDone {
			t.Fatalf("unexpected action result: %+v", res)
		}
	})

	t.Run("reconnect_flow_and_step", func(t *testing.T) {
		var emptyFlow ReconnectFlowResponse
		if err := json.Unmarshal([]byte(`{"flow":null,"extra":1}`), &emptyFlow); err != nil {
			t.Fatalf("unmarshal empty flow: %v", err)
		}
		if emptyFlow.Flow != nil {
			t.Fatalf("expected nil flow, got %+v", emptyFlow.Flow)
		}

		raw := []byte(`{"ok":true,"flow":{"id":"flow-1","machine_id":3,"tool":"claude-code","step":"future_step","url":"https://example.invalid/login","user_code":"ABCD-1234","awaiting_code":true,"code":null,"message":null,"created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:01Z","finished_at":null},"extra":true}`)
		var step ReconnectStepResponse
		if err := json.Unmarshal(raw, &step); err != nil {
			t.Fatalf("unmarshal step: %v", err)
		}
		if !step.OK || step.Flow.ID != "flow-1" || step.Flow.Step != ReconnectStep("future_step") || !step.Flow.AwaitingCode {
			t.Fatalf("unexpected step response: %+v", step)
		}
		if _, err := json.Marshal(step); err != nil {
			t.Fatalf("marshal step: %v", err)
		}
	})

	t.Run("rotation_and_permissions", func(t *testing.T) {
		var rot RotationResponse
		if err := json.Unmarshal([]byte(`{"renewed":true,"next_at":"2026-12-27T10:00:00Z","token":"agora2-secret","extra":1}`), &rot); err != nil {
			t.Fatal(err)
		}
		if !rot.Renewed || rot.Token == nil || *rot.Token != "agora2-secret" {
			t.Fatalf("unexpected RotationResponse: %+v", rot)
		}

		var put PutPermissionResponse
		if err := json.Unmarshal([]byte(`{"ok":true,"id":8,"request_id":"req-1","state":"open","extra":1}`), &put); err != nil {
			t.Fatal(err)
		}
		if !put.OK || put.ID != 8 || put.RequestID != "req-1" || put.State != PermissionRequestStateOpen {
			t.Fatalf("unexpected PutPermissionResponse: %+v", put)
		}

		var ans PermissionAnswerResponse
		if err := json.Unmarshal([]byte(`{"request_id":"req-1","state":"allowed","decision":"allow","reason":"approved","input_sha256":"abc","decided_at":"2026-12-20T10:01:00Z","extra":1}`), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.State != PermissionRequestStateAllowed || ans.Decision == nil || *ans.Decision != PermissionDecisionAllow {
			t.Fatalf("unexpected PermissionAnswerResponse: %+v", ans)
		}
		if _, err := json.Marshal(ans); err != nil {
			t.Fatal(err)
		}
	})
}
