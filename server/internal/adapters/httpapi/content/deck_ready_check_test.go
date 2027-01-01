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

func TestReadyRefusalNamesThePositionOfThePendingPanel(t *testing.T) {
	env := newWave4aEnv(t)
	ctx := context.Background()
	deckID := env.seedDeck(t, "Position", "decide", "draft", "human")
	if _, err := env.content.AddBlock(ctx, env.operator, env.threadID, deckID, contentapp.AddBlockInput{Type: "text", Content: "Intro"}); err != nil {
		t.Fatalf("intro: %v", err)
	}
	block, err := env.content.AddBlock(ctx, env.operator, env.threadID, deckID, contentapp.AddBlockInput{
		Type: "text", Content: "## Costs", ToWrite: true,
	})
	if err != nil {
		t.Fatalf("announce: %v", err)
	}
	var position int
	if err := env.pool.QueryRow(ctx, `SELECT position FROM blocks WHERE id = $1`, block.ID).Scan(&position); err != nil {
		t.Fatalf("position: %v", err)
	}
	if position < 2 {
		t.Fatalf("the announced panel sits at position %d, want one after the intro", position)
	}
	path := fmt.Sprintf("/api/v3/ui/threads/%d/decks/%d/ready", env.threadID, deckID)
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
	if got := panel["position"]; got != float64(position) {
		t.Fatalf("refusal names position %v, want %d", got, position)
	}
}

func TestReadyWarnsOnlyAnotherAgentWhileTheOwnerSessionLives(t *testing.T) {
	env := newWave4aEnv(t)
	ctx := context.Background()
	name := func(writer domain.ActorIdentity) string { return writer.Handle() }
	owner := domain.Actor{Kind: domain.ActorSession, UserID: env.userID, AgentID: env.authorID, SessionID: env.newSess, AgentName: "author", MachineName: "laptop"}

	readyDeck := func(t *testing.T, title string) int64 {
		t.Helper()
		deckID := env.seedDeck(t, title, "decide", "draft", "human")
		if _, err := env.content.AddBlock(ctx, env.operator, env.threadID, deckID, contentapp.AddBlockInput{Type: "text", Content: "Intro"}); err != nil {
			t.Fatalf("intro: %v", err)
		}
		return deckID
	}
	hasWarning := func(res contentapp.SetDeckReadyResult) bool {
		for _, w := range res.Warnings {
			if w.Code == domain.DeckWarningNotDocumentOwner {
				return true
			}
		}
		return false
	}

	t.Run("the owner's own delivery carries no warning", func(t *testing.T) {
		deckID := readyDeck(t, "Owner delivers")
		res, err := env.content.SetDeckReady(ctx, owner, env.threadID, deckID, false, true, false, name)
		if err != nil {
			t.Fatalf("owner delivers: %v", err)
		}
		if hasWarning(res) {
			t.Fatalf("the owner got a not_document_owner warning: %+v", res.Warnings)
		}
	})

	t.Run("with every panel written, another agent delivers and gets the warning", func(t *testing.T) {
		reviewer := addReviewer(t, env)
		deckID := readyDeck(t, "All written")
		res, err := env.content.SetDeckReady(ctx, reviewer, env.threadID, deckID, false, true, false, name)
		if err != nil {
			t.Fatalf("reviewer delivers a written document: %v", err)
		}
		if !hasWarning(res) {
			t.Fatalf("no not_document_owner warning on a written document: %+v", res.Warnings)
		}
	})
}

func addReviewer(t *testing.T, env *wave4aEnv) domain.Actor {
	t.Helper()
	ctx := context.Background()
	var machineID, agentID, sessionID int64
	if err := env.pool.QueryRow(ctx, `SELECT machine_id FROM agents WHERE id = $1`, env.authorID).Scan(&machineID); err != nil {
		t.Fatalf("machine of the author: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'ai', 'reviewer', 'agora', $2, $2) RETURNING id`, machineID, env.now).Scan(&agentID); err != nil {
		t.Fatalf("reviewer agent: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'rev4a', 'cli', 'poll', $2, $2) RETURNING id`, agentID, env.now).Scan(&sessionID); err != nil {
		t.Fatalf("reviewer session: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		env.threadID, agentID, sessionID, env.now); err != nil {
		t.Fatalf("reviewer participant: %v", err)
	}
	return domain.Actor{Kind: domain.ActorSession, UserID: env.userID, AgentID: agentID, SessionID: sessionID, AgentName: "reviewer", MachineName: "box"}
}
