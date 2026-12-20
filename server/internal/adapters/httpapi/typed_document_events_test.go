package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// The document lines written by the handlers are typed JSON (#1163); the screen
// still reads the legacy keys, which the wire projection gives back.
func TestTypedDocumentEventsKeepTheLegacyWire(t *testing.T) {
	human := domain.HumanEventActor("Louis")
	cases := []struct {
		name string
		ev   domain.DocumentEvent
		want map[string]any
	}{
		{"deck archived", domain.DocumentEvent{Actor: human, ArchiveAction: domain.DocumentArchiveActionArchive, Deck: true, DocumentID: 9, ThreadID: 5, Title: "Plan"},
			map[string]any{"archive_doc": "archiver", "document": float64(9), "fil": float64(5), "qui": "Louis", "titre": "Plan", "travail": true}},
		{"deck unpinned", domain.DocumentEvent{Actor: human, Deck: true, DocumentID: 9, PinAction: domain.DocumentPinActionUnpin, ThreadID: 5, Title: "Plan"},
			map[string]any{"epingle_doc": "desepingler", "document": float64(9), "qui": "Louis"}},
		{"review exit", domain.DocumentEvent{Actor: human, ArchiveAction: domain.DocumentArchiveActionArchive, Deck: true, DocumentID: 9, Done: true, Feedback: true, Filed: true, Round: 2, Summary: "1 remark", ThreadID: 5, Title: "Plan"},
			map[string]any{"fini": true, "range": true, "retours": true, "round": float64(2), "resume": "1 remark", "archive_doc": "archiver"}},
		{"files added", deckFilesEvent(deckFileGroupInput{by: "agent", whoName: "Zed", title: "Plan", deckID: 9, threadID: 5}, []int64{3, 4}, 2, timeForTest()),
			map[string]any{"fichiers": float64(2), "qui": "Zed", "travail": true, "document": float64(9)}},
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
		if _, leaked := stored["qui"]; leaked {
			t.Errorf("%s: the stored JSON must be typed, got %s", c.name, raw)
		}
		_, wire := normalizeSystemEvent(string(kind), stored, "", "")
		for k, want := range c.want {
			if fmt.Sprint(wire[k]) != fmt.Sprint(want) {
				t.Errorf("%s: wire[%q] = %v, want %v (%v)", c.name, k, wire[k], want, wire)
			}
		}
	}
}

func timeForTest() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC) }
