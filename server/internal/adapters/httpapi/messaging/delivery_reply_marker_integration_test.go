package messaging_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

// TestDeliveryReplyAndAnsweredCardMarker_PG17 verifies end-to-end that:
//   - a free-text answer to a question card (POST /api/v3/ui/answer) is
//     delivered with reply_to=<card_id> and answered_request=true;
//   - a plain free message (defaulted reply_to) omits both fields;
//   - an explicit reply to a regular message emits reply_to only.
func TestDeliveryReplyAndAnsweredCardMarker_PG17(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	agentSID, agentCode, _ := h.DeclareSession(t, "card-asker")
	tid := h.OpenThread(t, "Card answer marker thread", 0, "card-asker@workstation#"+agentCode)

	var humanHandle string
	if err := h.Pool.QueryRow(ctx, `SELECT name || '@odea' FROM agents WHERE agent_type = 'human' AND user_id = $1 LIMIT 1`, h.OwnerUserID).Scan(&humanHandle); err != nil {
		var humanID int64
		if err := h.Pool.QueryRow(ctx, `
			INSERT INTO agents (name, machine_id, agent_type, user_id)
			VALUES ('owner', $1, 'human', $2)
			RETURNING id
		`, h.MachineID, h.OwnerUserID).Scan(&humanID); err != nil {
			t.Fatalf("create human agent: %v", err)
		}
		humanHandle = "owner@odea"
	}

	// Drain initial thread-open items so we only inspect the new messages.
	if items, cursor := h.Deliver(t, agentSID, ""); len(items) > 0 {
		h.Ack(t, agentSID, cursor)
	}

	// 1. Agent asks a question card with options.
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Which option should we take?",
		"request": map[string]any{
			"recipients":  []string{humanHandle},
			"question":    true,
			"confirm":     true,
			"options":     []string{"Option A", "Option B"},
			"recommended": 0,
		},
	}, h.SessionHeaders(agentCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var cardOut struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &cardOut); err != nil {
		t.Fatalf("decode card: %v", err)
	}
	cardID := cardOut.Message.ID

	// 2. Human answers via POST /api/v3/ui/answer using free text only (no option selected).
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/answer", map[string]any{
		"request_id": cardID,
		"body":       "Go with option B directly.",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var ansOut struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &ansOut); err != nil {
		t.Fatalf("decode ui answer: %v", err)
	}
	answerMsgID := ansOut.Message.ID

	// 3. Human posts a plain free message (reply_to omitted -> defaulted).
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Separate plain note.",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var plainOut struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &plainOut); err != nil {
		t.Fatalf("decode plain message: %v", err)
	}
	plainMsgID := plainOut.Message.ID

	// 4. Human posts an explicit reply to the plain message (not an answered card).
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content":  "Explicit follow-up on the note.",
		"reply_to": plainMsgID,
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var replyOut struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &replyOut); err != nil {
		t.Fatalf("decode explicit reply: %v", err)
	}
	explicitReplyID := replyOut.Message.ID

	// 5. Fetch via POST /api/v3/connector/wait and inspect the serialized JSON payload.
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/connector/wait", map[string]any{
		"wait":  0,
		"limit": 50,
		"sessions": []map[string]any{
			{"session_id": agentSID, "after": "", "listening": true},
		},
	}, h.MachHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	var waitOut struct {
		Sessions []struct {
			SessionID int64 `json:"session_id"`
			Items     []struct {
				Kind    string         `json:"kind"`
				Message map[string]any `json:"message"`
			} `json:"items"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &waitOut); err != nil {
		t.Fatalf("decode connector wait: %v; body=%s", err, string(raw))
	}

	byID := make(map[int64]map[string]any)
	for _, s := range waitOut.Sessions {
		if s.SessionID != agentSID {
			continue
		}
		for _, it := range s.Items {
			if it.Kind != "message" || it.Message == nil {
				continue
			}
			if id, ok := it.Message["id"].(float64); ok {
				byID[int64(id)] = it.Message
			}
		}
	}

	ansMsg, ok := byID[answerMsgID]
	if !ok {
		t.Fatalf("card answer message %d missing from connector wait: %s", answerMsgID, string(raw))
	}
	if got, _ := ansMsg["reply_to"].(float64); int64(got) != cardID {
		t.Errorf("card answer reply_to = %#v, want %d", ansMsg["reply_to"], cardID)
	}
	if got, _ := ansMsg["answered_request"].(bool); !got {
		t.Errorf("card answer answered_request = %#v, want true", ansMsg["answered_request"])
	}

	plainMsg, ok := byID[plainMsgID]
	if !ok {
		t.Fatalf("plain message %d missing from connector wait: %s", plainMsgID, string(raw))
	}
	if _, exists := plainMsg["reply_to"]; exists {
		t.Errorf("plain message must omit reply_to, got %#v", plainMsg["reply_to"])
	}
	if _, exists := plainMsg["answered_request"]; exists {
		t.Errorf("plain message must omit answered_request, got %#v", plainMsg["answered_request"])
	}

	explicitMsg, ok := byID[explicitReplyID]
	if !ok {
		t.Fatalf("explicit reply message %d missing from connector wait: %s", explicitReplyID, string(raw))
	}
	if got, _ := explicitMsg["reply_to"].(float64); int64(got) != plainMsgID {
		t.Errorf("explicit reply reply_to = %#v, want %d", explicitMsg["reply_to"], plainMsgID)
	}
	if _, exists := explicitMsg["answered_request"]; exists {
		t.Errorf("explicit reply to non-card must omit answered_request, got %#v", explicitMsg["answered_request"])
	}
}
