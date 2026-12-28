package messaging

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
)

func TestBuildMessagesPageJSONSystemEventParity(t *testing.T) {
	t.Parallel()

	h := NewHandler(Deps{Reads: &httpx.ReadModel{}})
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	page := messagingapp.MessagePage{
		Items: []domain.Message{
			{
				ID:        1,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   `Document "Parity Report" deposited by api-core-gemini@host-a`,
				Event:     "document",
				CreatedAt: now,
			},
			{
				ID:        2,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "Unstructured document line",
				Event:     "document",
				CreatedAt: now,
			},
			{
				ID:        3,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "api-core-gemini@host-a left the thread.",
				Event:     "left",
				CreatedAt: now,
			},
		},
		Total: 3,
	}

	raw, err := json.Marshal(mustPage(t)(h.buildMessagesPageJSON(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, page)))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	items := resp.Items
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %#v", items)
	}

	// Item 0: parsed document event with structured qui + titre.
	if items[0]["event"] != "document" {
		t.Fatalf("item[0].event = %#v, want document", items[0]["event"])
	}
	ed0, ok := items[0]["event_data"].(map[string]any)
	if !ok || actorName(ed0) != "api-core-gemini@host-a" || ed0["title"] != "Parity Report" {
		t.Fatalf("item[0].event_data = %#v", items[0]["event_data"])
	}

	// Item 1: unparseable document event omits event and event_data for safe raw content fallback.
	if _, hasEvent := items[1]["event"]; hasEvent {
		t.Fatalf("item[1] should omit event on fallback, got %#v", items[1]["event"])
	}
	if _, hasData := items[1]["event_data"]; hasData {
		t.Fatalf("item[1] should omit event_data on fallback, got %#v", items[1]["event_data"])
	}

	// Item 2: left event names who left.
	if items[2]["event"] != "left" {
		t.Fatalf("item[2].event = %#v, want left", items[2]["event"])
	}
	ed2, ok := items[2]["event_data"].(map[string]any)
	if !ok {
		t.Fatalf("item[2].event_data = %#v", items[2]["event_data"])
	}
	if ed2["who"] != "api-core-gemini@host-a" {
		t.Fatalf("item[2].event_data.who = %#v", ed2["who"])
	}
}

func actorName(d map[string]any) string {
	a, _ := d["actor"].(map[string]any)
	n, _ := a["name"].(string)
	return n
}

// gw is the gateway detail of an event's data.
