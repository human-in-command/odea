package content_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func TestReadyRefusesWhileAPanelIsToWriteUntilConfirmed(t *testing.T) {
	setup := func(t *testing.T, title string) (*wave4aEnv, string, int64) {
		t.Helper()
		env := newWave4aEnv(t)
		deckID := env.seedDeck(t, title, "decide", "draft", "human")
		block, err := env.content.AddBlock(context.Background(), env.operator, env.threadID, deckID, contentapp.AddBlockInput{
			Type: "text", Content: "## Costs", ToWrite: true,
		})
		if err != nil {
			t.Fatalf("announce: %v", err)
		}
		return env, fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/ready", env.threadID, deckID), block.ID
	}

	t.Run("refused with check_writing, and nothing is delivered", func(t *testing.T) {
		env, path, _ := setup(t, "Costs refused")
		code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true})
		if code != http.StatusConflict || out["error"] != "draft_in_progress" {
			t.Fatalf("ready with check_writing = %d %v, want 409 draft_in_progress", code, out)
		}
		if _, body := env.do(t, http.MethodGet, path[:len(path)-len("/ready")], nil); body["state"] != "draft" {
			t.Fatalf("the deck moved after a refusal: state %v", body["state"])
		}
	})

	t.Run("the refusal names the writer and the session holding the panel", func(t *testing.T) {
		env, path, blockID := setup(t, "Costs held")
		ctx := context.Background()
		author := domain.Actor{Kind: domain.ActorSession, UserID: env.userID, AgentID: env.authorID, SessionID: env.newSess, AgentName: "author", MachineName: "laptop"}
		if err := env.content.TakePanel(ctx, author, contentapp.PanelClaimInput{
			ThreadID: env.threadID, BlockID: blockID, Name: func(writer domain.ActorIdentity) string { return writer.Handle() },
		}); err != nil {
			t.Fatalf("take: %v", err)
		}
		var sessionCode string
		if err := env.pool.QueryRow(ctx, `SELECT code FROM sessions WHERE id = $1`, env.newSess).Scan(&sessionCode); err != nil {
			t.Fatalf("session code: %v", err)
		}
		code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true})
		if code != http.StatusConflict {
			t.Fatalf("ready = %d %v, want 409", code, out)
		}
		details, _ := out["details"].(map[string]any)
		panels, _ := details["panels"].([]any)
		if len(panels) != 1 {
			t.Fatalf("details = %v, want one panel", details)
		}
		panel, _ := panels[0].(map[string]any)
		if panel["progress"] != "writing" {
			t.Fatalf("panel progress = %v, want writing", panel["progress"])
		}
		writer, _ := panel["writer"].(string)
		if writer == "" || !strings.HasSuffix(writer, "#"+sessionCode) {
			t.Fatalf("panel writer = %q, want the name and the session code #%s", writer, sessionCode)
		}
	})

	t.Run("confirm delivers the draft", func(t *testing.T) {
		env, path, _ := setup(t, "Costs confirmed")
		if code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true, "confirm": true}); code >= 300 {
			t.Fatalf("ready with confirm = %d %v", code, out)
		}
	})

	t.Run("without check_writing the call succeeds as before", func(t *testing.T) {
		env, path, _ := setup(t, "Costs unchecked")
		if code, out := env.do(t, http.MethodPost, path, nil); code >= 300 {
			t.Fatalf("ready without check_writing = %d %v", code, out)
		}
	})

	t.Run("a withdrawal is never checked", func(t *testing.T) {
		env, path, _ := setup(t, "Costs withdrawn")
		if code, out := env.do(t, http.MethodPost, path, map[string]any{"check_writing": true, "withdraw": true}); code >= 300 {
			t.Fatalf("withdraw with check_writing = %d %v", code, out)
		}
	})
}
