package orchestration

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestDeliveryWireBytesFrozen freezes the exact JSON wire bytes emitted by
// Batch 1D delivery endpoints after moving their response types to shared/apiv3.
func TestDeliveryWireBytesFrozen(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	t.Run("connector_wait_items_and_rejections", func(t *testing.T) {
		bcLocal := DeliveryItemToJSON(domain.DeliveryItem{
			Kind:           string(domain.DeliveryItemKindBreadcrumb),
			Cursor:         "0.11",
			BreadcrumbID:   11,
			ThreadID:       5,
			ThreadSubject:  "Topic",
			BreadcrumbKind: domain.BreadcrumbKindLifeSign,
			Content:        "alive",
			CreatedAt:      at,
			AuthorHandle:   "bob@m",
			AuthorName:     "Bob",
		})
		bcExternal := DeliveryItemToJSON(domain.DeliveryItem{
			Kind:                   string(domain.DeliveryItemKindBreadcrumb),
			Cursor:                 "0.12",
			BreadcrumbID:           12,
			ThreadID:               5,
			ThreadSubject:          "Topic",
			BreadcrumbKind:         domain.BreadcrumbKindInvitation,
			Content:                "joined",
			CreatedAt:              at,
			AuthorAgentID:          9,
			AuthorName:             "Guest",
			AuthorType:             "codex",
			AuthorExternal:         true,
			AuthorPublicNameSource: "display_name",
			AuthorOwnerName:        "Alice",
		})
		msg := DeliveryItemToJSON(domain.DeliveryItem{
			Kind:            string(domain.DeliveryItemKindMessage),
			Cursor:          "15.12",
			MessageID:       15,
			ThreadID:        5,
			ThreadSubject:   "Topic",
			MessageKind:     domain.MessageKindRequest,
			Content:         "please check",
			CreatedAt:       at,
			AuthorHandle:    "bob@m",
			AuthorName:      "Bob",
			AuthorType:      "codex",
			AuthorRepo:      "/repo",
			AuthorCode:      "ab12",
			AuthorRole:      "dev",
			IsRequest:       true,
			RequestForMe:    true,
			ReplyTo:         10,
			AnsweredRequest: true,
			Files: []domain.MessageFile{{
				ID:          7,
				Name:        "note.txt",
				ContentType: "text/plain",
				SizeBytes:   12,
			}},
		})
		sysMsg := DeliveryItemToJSON(domain.DeliveryItem{
			Kind:          string(domain.DeliveryItemKindMessage),
			Cursor:        "16.12",
			MessageID:     16,
			ThreadID:      5,
			ThreadSubject: "Topic",
			MessageKind:   domain.MessageKindSystem,
			Content:       "closed",
			CreatedAt:     at,
		})
		successor := int64(99)
		servedVersion := "v1.0.0"
		resp := connectorWaitResponseJSON{
			Sessions: []apiv3.ConnectorWaitSessionPage{{
				SessionID: 61,
				Items:     []apiv3.DeliveryItem{bcLocal, bcExternal, msg, sysMsg},
			}},
			Rejected: []apiv3.ConnectorWaitRejected{{
				SessionID: 62,
				Code:      domain.WaitRejectedSessionEnded,
				Cause:     "Session has ended.",
				Successor: &successor,
			}},
			Actions:       []apiv3.Action{},
			Woken:         true,
			ToReread:      false,
			ServerTime:    at.Format(time.RFC3339Nano),
			ServedVersion: &servedVersion,
		}
		got, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"sessions":[{"session_id":61,"items":[{"kind":"breadcrumb","cursor":"0.11","breadcrumb":{"id":11,"kind":"life_sign","line":"alive","created_at":"2026-12-20T12:00:00Z","thread":{"id":5,"subject":"Topic"},"from":{"handle":"bob@m","name":"Bob"}}},{"kind":"breadcrumb","cursor":"0.12","breadcrumb":{"id":12,"kind":"invitation","line":"joined","created_at":"2026-12-20T12:00:00Z","thread":{"id":5,"subject":"Topic"},"from":{"handle":null,"external":true,"public_name_source":"display_name","owner_display_name":"Alice","ref":"agent:9","name":"Guest","display_name":"Guest"},"external":true}},{"kind":"message","cursor":"15.12","message":{"id":15,"kind":"request","content":"please check","created_at":"2026-12-20T12:00:00Z","thread":{"id":5,"subject":"Topic"},"author":{"name":"Bob","agent_type":"codex","handle":"bob@m","repo":"/repo","session_code":"ab12","session_role":"dev"},"files":[{"id":7,"name":"note.txt","content_type":"text/plain","size_bytes":12,"archived":false}],"request":{"for_me":true},"reply_to":10,"answered_request":true}},{"kind":"message","cursor":"16.12","message":{"id":16,"kind":"system","content":"closed","created_at":"2026-12-20T12:00:00Z","thread":{"id":5,"subject":"Topic"},"author":null}}]}],"rejected":[{"session_id":62,"code":"session_ended","cause":"Session has ended.","successor":99}],"actions":[],"woken":true,"to_reread":false,"server_time":"2026-12-20T12:00:00Z","served_version":"v1.0.0"}`
		if string(got) != want {
			t.Fatalf("connector wait wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("connector_wait_request_targets", func(t *testing.T) {
		item := DeliveryItemToJSON(domain.DeliveryItem{
			Kind:           string(domain.DeliveryItemKindMessage),
			Cursor:         "20.0",
			MessageID:      20,
			ThreadID:       5,
			ThreadSubject:  "Topic",
			MessageKind:    domain.MessageKindRequest,
			Content:        "please check",
			CreatedAt:      at,
			AuthorHandle:   "bob@m",
			AuthorName:     "Bob",
			AuthorType:     "codex",
			IsRequest:      true,
			RequestForMe:   false,
			RequestTargets: []string{"alice@m", "agent of Carol · Claude Code"},
		})
		got, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"kind":"message","cursor":"20.0","message":{"id":20,"kind":"request","content":"please check","created_at":"2026-12-20T12:00:00Z","thread":{"id":5,"subject":"Topic"},"author":{"name":"Bob","agent_type":"codex","handle":"bob@m"},"request":{"for_me":false,"targets":["alice@m","agent of Carol · Claude Code"]}}}`
		if string(got) != want {
			t.Fatalf("request targets wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("connector_acks", func(t *testing.T) {
		cursor := "15.12"
		code := domain.DeliveryAckInvalidCursor
		cause := "Invalid cursor."
		resp := apiv3.ConnectorAcksResponse{
			Acks: []apiv3.ConnectorAckEntry{
				{SessionID: 61, Taken: true, Cursor: &cursor},
				{SessionID: 62, Taken: false, Code: &code, Cause: &cause},
			},
		}
		got, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"acks":[{"session_id":61,"taken":true,"cursor":"15.12"},{"session_id":62,"taken":false,"code":"invalid_cursor","cause":"Invalid cursor."}]}`
		if string(got) != want {
			t.Fatalf("acks wire mismatch:\n got: %s\nwant: %s", got, want)
		}
	})

	t.Run("claim_pending_and_served_welcome", func(t *testing.T) {
		claimGot, err := json.Marshal(apiv3.ClaimDeliveryResponse{
			OK:        true,
			SessionID: 61,
			Deliverer: domain.DelivererConnector,
			ClaimedAt: at.Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"ok":true,"session_id":61,"deliverer":"connector","claimed_at":"2026-12-20T12:00:00Z"}`; string(claimGot) != want {
			t.Fatalf("claim wire mismatch:\n got: %s\nwant: %s", claimGot, want)
		}

		pendingGot, err := json.Marshal(apiv3.PendingLineResponse{LineID: 42})
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"line_id":42}`; string(pendingGot) != want {
			t.Fatalf("pending wire mismatch:\n got: %s\nwant: %s", pendingGot, want)
		}

		deliveredGot, err := json.Marshal(apiv3.PendingDeliveredResponse{OK: true, Placed: true})
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"ok":true,"placed":true}`; string(deliveredGot) != want {
			t.Fatalf("pending delivered wire mismatch:\n got: %s\nwant: %s", deliveredGot, want)
		}

		welcomeGot, err := json.Marshal(apiv3.ServedWelcomeResponse{
			SessionID:     61,
			Tool:          "claude-code",
			Source:        "startup",
			Characters:    120,
			Bytes:         128,
			MaxCharacters: 10000,
			MaxBytes:      0,
			Short:         false,
			ServedAt:      at.Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"session_id":61,"tool":"claude-code","source":"startup","characters":120,"bytes":128,"max_characters":10000,"max_bytes":0,"short":false,"served_at":"2026-12-20T12:00:00Z"}`; string(welcomeGot) != want {
			t.Fatalf("served welcome wire mismatch:\n got: %s\nwant: %s", welcomeGot, want)
		}
	})
}
