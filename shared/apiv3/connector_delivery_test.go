package apiv3

import (
	"encoding/json"
	"testing"
)

func TestConnectorDeliveryClosedLists(t *testing.T) {
	t.Parallel()

	for _, c := range AllWaitRejectedCodes() {
		if !c.Valid() {
			t.Fatalf("AllWaitRejectedCodes entry %q failed Valid()", c)
		}
	}
	if WaitRejectedCode("ok").Valid() {
		t.Fatal("unknown WaitRejectedCode reported valid")
	}

	for _, k := range AllDeliveryItemKinds() {
		if !k.Valid() {
			t.Fatalf("AllDeliveryItemKinds entry %q failed Valid()", k)
		}
	}
	if DeliveryItemKind("event").Valid() {
		t.Fatal("unknown DeliveryItemKind reported valid")
	}

	for _, k := range AllBreadcrumbKinds() {
		if !k.Valid() {
			t.Fatalf("AllBreadcrumbKinds entry %q failed Valid()", k)
		}
	}
	if BreadcrumbKind("unknown").Valid() {
		t.Fatal("unknown BreadcrumbKind reported valid")
	}

	for _, k := range AllMessageKinds() {
		if !k.Valid() {
			t.Fatalf("AllMessageKinds entry %q failed Valid()", k)
		}
	}
	if MessageKind("event").Valid() {
		t.Fatal("unknown MessageKind reported valid")
	}

	for _, c := range AllDeliveryAckCodes() {
		if !c.Valid() {
			t.Fatalf("AllDeliveryAckCodes entry %q failed Valid()", c)
		}
	}
	if DeliveryAckCode("ok").Valid() {
		t.Fatal("unknown DeliveryAckCode reported valid")
	}

	for _, d := range AllDeliverers() {
		if !d.Valid() {
			t.Fatalf("AllDeliverers entry %q failed Valid()", d)
		}
	}
	if Deliverer("other").Valid() {
		t.Fatal("unknown Deliverer reported valid")
	}
}

func TestConnectorDeliveryWireRoundTripAndUnknownValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		new  func() any
	}{
		{
			name: "connector_wait_with_breadcrumb_message_and_unknown_codes",
			raw:  `{"sessions":[{"session_id":61,"items":[{"kind":"breadcrumb","cursor":"0.12","breadcrumb":{"id":12,"kind":"future_bc","line":"joined","created_at":"2026-12-20T00:00:00Z","thread":{"id":5,"subject":"Topic"},"from":{"handle":null,"external":true,"public_name_source":"display_name","owner_display_name":"Alice","ref":"a1","name":"External","display_name":"External"},"external":true}},{"kind":"message","cursor":"15.12","message":{"id":15,"kind":"future_msg","content":"hello","created_at":"2026-12-20T00:01:00Z","thread":{"id":5,"subject":"Topic"},"author":{"name":"Bob","agent_type":"codex","handle":"bob@m","repo":"/r","session_code":"ab12","session_role":"dev"},"files":[{"id":7,"name":"note.txt","content_type":"text/plain","size_bytes":12,"archived":false}],"request":{"for_me":true},"reply_to":10,"answered_request":true}}]}],"rejected":[{"session_id":62,"code":"future_rej","cause":"Moved","successor":99}],"actions":[{"id":1}],"woken":true,"to_reread":false,"server_time":"2026-12-20T00:01:01Z","served_version":"v1.0.0"}`,
			new:  func() any { return &ConnectorWaitResponse{} },
		},
		{
			name: "connector_wait_system_message_and_local_breadcrumb",
			raw:  `{"sessions":[{"session_id":61,"items":[{"kind":"breadcrumb","cursor":"0.13","breadcrumb":{"id":13,"kind":"life_sign","line":"alive","created_at":"2026-12-20T00:00:00Z","thread":{"id":5,"subject":"Topic"},"from":{"handle":"bob@m","name":"Bob"}}},{"kind":"message","cursor":"16.13","message":{"id":16,"kind":"system","content":"joined","created_at":"2026-12-20T00:01:00Z","thread":{"id":5,"subject":"Topic"},"author":null}}]}],"rejected":[],"actions":[],"woken":false,"to_reread":true,"server_time":"2026-12-20T00:01:01Z"}`,
			new:  func() any { return &ConnectorWaitResponse{} },
		},
		{
			name: "connector_acks",
			raw:  `{"acks":[{"session_id":61,"taken":true,"cursor":"15.12"},{"session_id":62,"taken":false,"code":"future_ack","cause":"Future cause."}]}`,
			new:  func() any { return &ConnectorAcksResponse{} },
		},
		{
			name: "claim_delivery",
			raw:  `{"ok":true,"session_id":61,"deliverer":"future_deliverer","claimed_at":"2026-12-20T00:01:01Z"}`,
			new:  func() any { return &ClaimDeliveryResponse{} },
		},
		{
			name: "pending_line",
			raw:  `{"line_id":42}`,
			new:  func() any { return &PendingLineResponse{} },
		},
		{
			name: "pending_delivered",
			raw:  `{"ok":true,"placed":true}`,
			new:  func() any { return &PendingDeliveredResponse{} },
		},
		{
			name: "served_welcome",
			raw:  `{"session_id":61,"tool":"claude-code","source":"startup","characters":100,"bytes":110,"max_characters":10000,"max_bytes":0,"short":false,"served_at":"2026-12-20T00:01:01Z"}`,
			new:  func() any { return &ServedWelcomeResponse{} },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := tc.new()
			if err := json.Unmarshal([]byte(tc.raw), dst); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			got, err := json.Marshal(dst)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tc.raw {
				t.Fatalf("round-trip bytes:\n got %s\nwant %s", got, tc.raw)
			}
		})
	}
}

func TestConnectorDeliveryIgnoresUnknownFields(t *testing.T) {
	t.Parallel()

	raw := `{"sessions":[{"session_id":61,"extra":1,"items":[{"kind":"message","cursor":"1.0","extra":"x","message":{"id":1,"kind":"message","content":"hi","created_at":"t","thread":{"id":2,"subject":"s","extra":true},"author":null,"extra":2}}]}],"rejected":[{"session_id":62,"code":"session_ended","cause":"ended","extra":3}],"actions":[],"woken":false,"to_reread":false,"server_time":"t","future_top":"ok"}`
	var resp ConnectorWaitResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal with unknown fields: %v", err)
	}
	if len(resp.Sessions) != 1 || len(resp.Sessions[0].Items) != 1 || resp.Sessions[0].Items[0].Message == nil {
		t.Fatalf("unexpected decoded response: %+v", resp)
	}
	if len(resp.Rejected) != 1 || resp.Rejected[0].Code != WaitRejectedSessionEnded {
		t.Fatalf("unexpected decoded rejected: %+v", resp.Rejected)
	}
}
