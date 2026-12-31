package orchestration

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimehttp "odea/server/internal/adapters/httpapi/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestConnectorActionsReconnectPermissionsWireBytes freezes the exact JSON wire
// bytes for Batch 1B connector responses after moving those DTOs and closed
// enums to shared/apiv3.
func TestConnectorActionsReconnectPermissionsWireBytes(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	finished := ts.Add(5 * time.Second)
	instID := int64(7)
	threadID := int64(99)
	tool := "claude-code"
	cfg := "5"
	served := "0.1.94"
	token := "agora2-secret"
	reason := "approved"
	sha := "abc123"

	t.Run("connector_actions_and_result", func(t *testing.T) {
		act := httpx.ActionToJSON(domain.Action{
			ID:                   42,
			Type:                 domain.ActionTypeSessionSpawn,
			TargetInstallationID: &instID,
			RequesterKind:        domain.RequesterKindAgent,
			RequesterHandle:      "alice@sentinel",
			OriginThreadID:       &threadID,
			Depth:                1,
			State:                domain.ActionStateRequested,
			Parameters:           []byte(`{"tool":"claude-code"}`),
			Result:               nil,
			RequestedAt:          ts,
		})
		act.Tool = &tool
		act.AttachedDocs = []apiv3.AttachedDocSummary{{ID: 12, Title: "Brief", AccessMode: domain.DeckAccessModeRead}}
		act.TaskContract = &apiv3.TaskContract{OutputSchema: apiv3.OutputSchema{Type: "object", Required: []string{"ok"}}}

		got, err := json.Marshal(apiv3.ConnectorActionsResponse{
			Actions:       []apiv3.Action{act},
			Items:         []apiv3.Action{act},
			ServerTime:    ts.Format(time.RFC3339Nano),
			Configuration: &cfg,
			ServedVersion: &served,
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"actions":[{"id":42,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":7,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"alice@sentinel","origin_thread_id":99,"depth":1,"state":"requested","parameters":{"tool":"claude-code"},"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null,"thread_id":99,"tool":"claude-code","attached_docs":[{"id":12,"title":"Brief","access_mode":"read"}],"task_contract":{"output_schema":{"type":"object","required":["ok"]}}}],"items":[{"id":42,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":7,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"alice@sentinel","origin_thread_id":99,"depth":1,"state":"requested","parameters":{"tool":"claude-code"},"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null,"thread_id":99,"tool":"claude-code","attached_docs":[{"id":12,"title":"Brief","access_mode":"read"}],"task_contract":{"output_schema":{"type":"object","required":["ok"]}}}],"server_time":"2026-12-20T10:00:00Z","configuration":"5","served_version":"0.1.94"}`
		if string(got) != want {
			t.Fatalf("actions got %s, want %s", got, want)
		}

		resAct := httpx.ActionToJSON(domain.Action{
			ID:              42,
			Type:            domain.ActionTypeSessionSpawn,
			RequesterKind:   domain.RequesterKindHuman,
			RequesterHandle: "louis@sentinel",
			State:           domain.ActionStateDone,
			Parameters:      []byte(`{}`),
			Result:          []byte(`{"status":"done"}`),
			RequestedAt:     ts,
			FinishedAt:      &finished,
		})
		gotRes, err := json.Marshal(apiv3.ConnectorActionResultResponse{Action: resAct})
		if err != nil {
			t.Fatal(err)
		}
		wantRes := `{"action":{"id":42,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":null,"target_tool_account_id":null,"requester_kind":"human","requester_handle":"louis@sentinel","origin_thread_id":null,"depth":0,"state":"done","parameters":{},"result":{"status":"done"},"requested_at":"2026-12-20T10:00:00Z","finished_at":"2026-12-20T10:00:05Z"}}`
		if string(gotRes) != wantRes {
			t.Fatalf("action result got %s, want %s", gotRes, wantRes)
		}
	})

	t.Run("reconnect_flow_and_step", func(t *testing.T) {
		gotNil, err := json.Marshal(apiv3.ReconnectFlowResponse{Flow: nil})
		if err != nil {
			t.Fatal(err)
		}
		if string(gotNil) != `{"flow":null}` {
			t.Fatalf("empty flow got %s", gotNil)
		}

		stream := runtimehttp.ReconnectStreamToJSON(domain.ReconnectStream{
			ID:           "flow-1",
			MachineID:    3,
			Tool:         "claude-code",
			Step:         domain.ReconnectStepLink,
			URL:          "https://example.invalid/login",
			UserCode:     "ABCD-1234",
			AwaitingCode: true,
			CreatedAt:    ts,
			UpdatedAt:    finished,
		})
		gotStep, err := json.Marshal(apiv3.ReconnectStepResponse{OK: true, Flow: stream})
		if err != nil {
			t.Fatal(err)
		}
		wantStep := `{"ok":true,"flow":{"id":"flow-1","machine_id":3,"tool":"claude-code","step":"link","url":"https://example.invalid/login","user_code":"ABCD-1234","awaiting_code":true,"code":null,"message":null,"created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:05Z","finished_at":null}}`
		if string(gotStep) != wantStep {
			t.Fatalf("step got %s, want %s", gotStep, wantStep)
		}
	})

	t.Run("rotation_and_permissions", func(t *testing.T) {
		gotRotNo, err := json.Marshal(apiv3.RotationResponse{
			Renewed: false,
			NextAt:  ts.Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatal(err)
		}
		if string(gotRotNo) != `{"renewed":false,"next_at":"2026-12-20T10:00:00Z"}` {
			t.Fatalf("rotation not renewed got %s", gotRotNo)
		}

		gotRotYes, err := json.Marshal(apiv3.RotationResponse{
			Renewed: true,
			NextAt:  ts.Format(time.RFC3339Nano),
			Token:   &token,
		})
		if err != nil {
			t.Fatal(err)
		}
		if string(gotRotYes) != `{"renewed":true,"next_at":"2026-12-20T10:00:00Z","token":"agora2-secret"}` {
			t.Fatalf("rotation renewed got %s", gotRotYes)
		}

		gotPut, err := json.Marshal(apiv3.PutPermissionResponse{
			OK:        true,
			ID:        8,
			RequestID: "req-1",
			State:     domain.PermissionRequestStateOpen,
		})
		if err != nil {
			t.Fatal(err)
		}
		if string(gotPut) != `{"ok":true,"id":8,"request_id":"req-1","state":"open"}` {
			t.Fatalf("put permission got %s", gotPut)
		}

		dec := apiv3.PermissionDecisionAllow
		gotAns, err := json.Marshal(apiv3.PermissionAnswerResponse{
			RequestID:   "req-1",
			State:       domain.PermissionRequestStateAllowed,
			Decision:    &dec,
			Reason:      &reason,
			InputSHA256: &sha,
			DecidedAt:   httpx.NullableTimeStr(&finished),
		})
		if err != nil {
			t.Fatal(err)
		}
		wantAns := `{"request_id":"req-1","state":"allowed","decision":"allow","reason":"approved","input_sha256":"abc123","decided_at":"2026-12-20T10:00:05Z"}`
		if string(gotAns) != wantAns {
			t.Fatalf("permission answer got %s, want %s", gotAns, wantAns)
		}
	})
}
