package content_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

// The grouped route sets several panels in one call, all or none, and refuses an
// archived deck.
func TestDeckVerdictsAllOrNothing(t *testing.T) {
	e := newWave4aEnv(t)
	ctx := context.Background()
	deckID := e.seedDeck(t, "Sorting", "decide", "ready", "human")
	var blocks []domain.Block
	for _, name := range []string{"One", "Two", "Three"} {
		b, err := e.content.AddBlock(ctx, e.operator, e.threadID, deckID, contentapp.AddBlockInput{
			Type: "text", Content: name, Choices: domain.DefaultDeckChoices(),
		})
		if err != nil {
			t.Fatalf("add %q: %v", name, err)
		}
		blocks = append(blocks, b)
	}
	path := fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/verdicts", e.threadID, deckID)
	verdicts := func(lastVersion int) map[string]any {
		var list []map[string]any
		for i, b := range blocks {
			version := b.Version
			if i == len(blocks)-1 {
				version = lastVersion
			}
			list = append(list, map[string]any{"block_id": b.ID, "status": "kept", "version": version})
		}
		return map[string]any{"verdicts": list}
	}
	statuses := func() []string {
		t.Helper()
		code, body := e.do(t, http.MethodGet, fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d", e.threadID, deckID), nil)
		if code != http.StatusOK {
			t.Fatalf("read deck: %d %v", code, body)
		}
		var out []string
		list, _ := body["blocks"].([]any)
		for _, x := range list {
			b, _ := x.(map[string]any)
			out = append(out, fmt.Sprint(b["status"]))
		}
		return out
	}

	stale := blocks[2].Version + 7
	if code, body := e.do(t, http.MethodPost, path, verdicts(stale)); code != http.StatusConflict {
		t.Fatalf("stale version: %d %v", code, body)
	}
	if got := fmt.Sprint(statuses()); got != "[to_review to_review to_review]" {
		t.Errorf("after a refusal nothing changes: %s", got)
	}

	code, body := e.do(t, http.MethodPost, path, verdicts(blocks[2].Version))
	if code != http.StatusOK {
		t.Fatalf("grouped verdicts: %d %v", code, body)
	}
	if set, _ := body["blocks"].([]any); len(set) != 3 {
		t.Errorf("blocks returned: %v", body)
	}
	if got := fmt.Sprint(statuses()); got != "[kept kept kept]" {
		t.Errorf("statuses: %s", got)
	}

	if code, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/archive", e.threadID, deckID), map[string]any{}); code != http.StatusOK {
		t.Fatalf("archive: %d %v", code, body)
	}
	if code, body := e.do(t, http.MethodPost, path, verdicts(blocks[2].Version+1)); code != http.StatusConflict || body["error"] != "document_archived" {
		t.Errorf("archived deck: %d %v", code, body)
	}
}
