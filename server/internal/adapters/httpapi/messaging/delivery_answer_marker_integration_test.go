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

func TestDeliveryCarriesAnswerMarker_PG17(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	agentSID, agentCode, agentID := h.DeclareSession(t, "deck-author")
	tid := h.OpenThread(t, "Deck answer marker thread", 0, "deck-author@workstation#"+agentCode)

	var deckID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO decks (thread_id, title, nature, audience, state, owner_agent, created_session, created_at, ready_at)
		VALUES ($1, 'Plan', 'read', 'human', 'ready', $2, $3, now(), now()) RETURNING id
	`, tid, agentID, agentSID).Scan(&deckID); err != nil {
		t.Fatalf("seed deck: %v", err)
	}
	if items, cursor := h.Deliver(t, agentSID, ""); len(items) > 0 {
		h.Ack(t, agentSID, cursor)
	}

	path := fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d", tid, deckID)
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, path+"/remarks", map[string]any{"body": "rework this"}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, path+"/feedback", map[string]any{"action": "send"}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var sent struct {
		MessageID int64 `json:"message_id"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil || sent.MessageID == 0 {
		t.Fatalf("decode feedback: %v; body=%s", err, raw)
	}
	var otherID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, team_id, kind, caused_by_agent, content, created_at)
		SELECT thread_id, owner_user_id, team_id, kind, caused_by_agent, 'Another system line', now()
		FROM messages WHERE id = $1 RETURNING id
	`, sent.MessageID).Scan(&otherID); err != nil {
		t.Fatalf("seed system line: %v", err)
	}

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
			Items []struct {
				Message map[string]any `json:"message"`
			} `json:"items"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &waitOut); err != nil {
		t.Fatalf("decode connector wait: %v; body=%s", err, raw)
	}
	byID := make(map[int64]map[string]any)
	for _, s := range waitOut.Sessions {
		for _, it := range s.Items {
			if id, ok := it.Message["id"].(float64); ok {
				byID[int64(id)] = it.Message
			}
		}
	}

	answer, ok := byID[sent.MessageID]
	if !ok || answer["carries_answer"] != true {
		t.Errorf("answer delivery = %v; body=%s", answer, raw)
	}
	other, ok := byID[otherID]
	if _, said := other["carries_answer"]; !ok || said {
		t.Errorf("other system line delivery = %v; body=%s", other, raw)
	}
}
