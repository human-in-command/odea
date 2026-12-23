package uiapitest

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// The document lines written by the handlers are typed JSON (#1163); the screen
// wire serves them as they were stored.
func TestTypedDocumentEventsReachTheWire(t *testing.T) {
	human := domain.HumanEventActor("Louis")
	cases := []struct {
		name string
		ev   domain.DocumentEvent
		want map[string]any
	}{
		{"deck archived", domain.DocumentEvent{Actor: human, ArchiveAction: domain.DocumentArchiveActionArchive, Deck: true, DocumentID: 9, ThreadID: 5, Title: "Plan"},
			map[string]any{"archive_action": "archive", "document_id": float64(9), "thread_id": float64(5), "title": "Plan", "deck": true}},
		{"deck unpinned", domain.DocumentEvent{Actor: human, Deck: true, DocumentID: 9, PinAction: domain.DocumentPinActionUnpin, ThreadID: 5, Title: "Plan"},
			map[string]any{"pin_action": "unpin", "document_id": float64(9)}},
		{"review exit", domain.DocumentEvent{Actor: human, ArchiveAction: domain.DocumentArchiveActionArchive, Deck: true, DocumentID: 9, Done: true, Feedback: true, Filed: true, Round: 2, Summary: "1 remark", ThreadID: 5, Title: "Plan"},
			map[string]any{"done": true, "filed": true, "feedback": true, "round": float64(2), "summary": "1 remark", "archive_action": "archive"}},
		{"files added", contenthttp.DeckFilesEvent(contenthttp.DeckFileGroupInput{By: "agent", WhoName: "Zed", Title: "Plan", DeckID: 9, ThreadID: 5}, []int64{3, 4}, 2, timeForTest()),
			map[string]any{"files": float64(2), "deck": true, "document_id": float64(9)}},
	}
	for _, c := range cases {
		kind, raw, err := domain.EncodeThreadEvent(c.ev)
		if err != nil {
			t.Fatalf("%s: encode: %v", c.name, err)
		}
		var stored map[string]any
		if err := json.Unmarshal(raw, &stored); err != nil {
			t.Fatal(err)
		}
		_, wire := httpx.NormalizeSystemEvent(string(kind), stored, "", "")
		if actorName(wire) == "" {
			t.Errorf("%s: no actor on the wire: %v", c.name, wire)
		}
		for k, want := range c.want {
			if fmt.Sprint(wire[k]) != fmt.Sprint(want) {
				t.Errorf("%s: wire[%q] = %v, want %v (%v)", c.name, k, wire[k], want, wire)
			}
		}
	}
}

func timeForTest() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC) }
