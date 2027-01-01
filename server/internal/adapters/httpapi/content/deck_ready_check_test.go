package content_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	contentapp "odea/server/internal/app/content"
)

func TestReadyRefusesWhileAPanelIsToWriteUntilConfirmed(t *testing.T) {
	setup := func(t *testing.T, title string) (*wave4aEnv, string) {
		t.Helper()
		env := newWave4aEnv(t)
		deckID := env.seedDeck(t, title, "decide", "draft", "human")
		if _, err := env.content.AddBlock(context.Background(), env.operator, env.threadID, deckID, contentapp.AddBlockInput{
			Type: "text", Content: "## Costs", ToWrite: true,
		}); err != nil {
			t.Fatalf("announce: %v", err)
		}
		return env, fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/ready", env.threadID, deckID)
	}

	t.Run("refused with check_writing, and nothing is delivered", func(t *testing.T) {
		env, path := setup(t, "Costs refused")
		code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true})
		if code != http.StatusConflict || out["error"] != "draft_in_progress" {
			t.Fatalf("ready with check_writing = %d %v, want 409 draft_in_progress", code, out)
		}
		if _, body := env.do(t, http.MethodGet, path[:len(path)-len("/ready")], nil); body["state"] != "draft" {
			t.Fatalf("the deck moved after a refusal: state %v", body["state"])
		}
	})

	t.Run("confirm delivers the draft", func(t *testing.T) {
		env, path := setup(t, "Costs confirmed")
		if code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true, "confirm": true}); code >= 300 {
			t.Fatalf("ready with confirm = %d %v", code, out)
		}
	})

	t.Run("without check_writing the call succeeds as before", func(t *testing.T) {
		env, path := setup(t, "Costs unchecked")
		if code, out := env.do(t, http.MethodPost, path, nil); code >= 300 {
			t.Fatalf("ready without check_writing = %d %v", code, out)
		}
	})

	t.Run("a withdrawal is never checked", func(t *testing.T) {
		env, path := setup(t, "Costs withdrawn")
		if code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true, "withdraw": true}); code >= 300 {
			t.Fatalf("withdraw with check_writing = %d %v", code, out)
		}
	})
}
