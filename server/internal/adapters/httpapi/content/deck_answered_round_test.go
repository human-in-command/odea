package content_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func TestAnsweredDeckRoundNeverMoves(t *testing.T) {
	type answered struct {
		e             *wave4aEnv
		base, deck    string
		first, second int64
		more          int64
		deckID        int64
		author        domain.Actor
	}
	setup := func(t *testing.T) answered {
		t.Helper()
		e := newWave4aEnv(t)
		ctx := context.Background()
		deckID := e.seedDeck(t, "Colours", "decide", "ready", "human")
		add := func(in contentapp.AddBlockInput) domain.Block {
			t.Helper()
			in.Type = "text"
			b, err := e.content.AddBlock(ctx, e.operator, e.threadID, deckID, in)
			if err != nil {
				t.Fatalf("add %q: %v", in.Content, err)
			}
			return b
		}
		first := add(contentapp.AddBlockInput{Content: "One", Choices: domain.DefaultDeckChoices()})
		second := add(contentapp.AddBlockInput{Content: "Two", Choices: domain.DefaultDeckChoices()})
		more := add(contentapp.AddBlockInput{Content: "More on two", Panel: &second.ID})
		a := answered{
			e: e, base: fmt.Sprintf("/api/v3/ui/threads/%d", e.threadID),
			deck: fmt.Sprintf("/decks/%d", deckID), first: first.ID, second: second.ID, more: more.ID, deckID: deckID,
			author: domain.Actor{Kind: domain.ActorSession, UserID: e.userID, AgentID: e.authorID, SessionID: e.newSess, AgentName: "author", MachineName: "laptop"},
		}
		block := fmt.Sprintf("/blocks/%d", second.ID)
		for _, call := range []struct {
			path string
			body map[string]any
		}{
			{block + "/remarks", map[string]any{"body": "Keep this one"}},
			{block + "/status", map[string]any{"status": "kept", "version": second.Version}},
			{a.deck + "/feedback", map[string]any{"action": "send"}},
		} {
			if code, out := e.do(t, http.MethodPost, a.base+call.path, call.body); code >= 300 {
				t.Fatalf("%s: %d %v", call.path, code, out)
			}
		}
		return a
	}
	read := func(t *testing.T, a answered, query string) string {
		t.Helper()
		code, body := a.e.do(t, http.MethodGet, a.base+a.deck+query, nil)
		if code != http.StatusOK {
			t.Fatalf("read %q: %d %v", query, code, body)
		}
		var out strings.Builder
		fmt.Fprint(&out, body["title"], body["question"], body["nature"])
		blocks, _ := body["blocks"].([]any)
		for _, x := range blocks {
			b, _ := x.(map[string]any)
			fmt.Fprint(&out, "\n", b["id"], b["position"], b["content"], b["status"], b["choices"], b["panel"], b["beside"])
			remarks, _ := b["remarks"].([]any)
			for _, r := range remarks {
				m, _ := r.(map[string]any)
				fmt.Fprint(&out, " / ", m["body"])
			}
		}
		return out.String()
	}
	post := func(t *testing.T, a answered, path string, body map[string]any) map[string]any {
		t.Helper()
		code, out := a.e.do(t, http.MethodPost, a.base+path, body)
		if code >= 300 {
			t.Fatalf("%s: %d %v", path, code, out)
		}
		return out
	}
	archive := func(t *testing.T, a answered) {
		t.Helper()
		if err := a.e.content.ToggleBlockArchive(context.Background(), a.author, a.e.threadID, a.second, true, 0, a.e.authorID, &a.e.newSess); err != nil {
			t.Fatalf("archive: %v", err)
		}
	}
	edit := func(t *testing.T, a answered) {
		t.Helper()
		content := "One again"
		if err := a.e.content.EditBlock(context.Background(), a.author, contentapp.EditBlockInput{
			ThreadID: a.e.threadID, BlockID: a.first, Version: 1, Content: &content, AgentID: a.e.authorID, SessionID: &a.e.newSess,
		}); err != nil {
			t.Fatalf("edit: %v", err)
		}
	}
	move := func(t *testing.T, a answered) {
		t.Helper()
		var top int64
		if err := a.e.content.MoveBlock(context.Background(), a.author, a.e.threadID, a.second, a.e.authorID, &a.e.newSess,
			contentapp.MoveBlockInput{Version: 2, After: &top}); err != nil {
			t.Fatalf("move: %v", err)
		}
	}
	question := func(t *testing.T, a answered) {
		t.Helper()
		asked := "Which shape?"
		if _, err := a.e.content.SetDeckQuestion(context.Background(), a.author, a.e.threadID, a.deckID, &asked); err != nil {
			t.Fatalf("question: %v", err)
		}
	}
	propose := func(t *testing.T, a answered) int64 {
		t.Helper()
		accepted := "Two, accepted"
		prop, _, err := a.e.content.CreateBlockProposal(context.Background(), a.author, a.e.threadID, a.second,
			contentapp.CreateBlockProposalInput{Content: &accepted})
		if err != nil {
			t.Fatalf("propose: %v", err)
		}
		return prop.ID
	}
	accept := func(t *testing.T, a answered) {
		t.Helper()
		ctx := context.Background()
		if _, err := a.e.pool.Exec(ctx, `UPDATE blocks SET owner_agent = $1 WHERE id = $2`, a.e.authorID, a.second); err != nil {
			t.Fatalf("owner: %v", err)
		}
		if _, _, err := a.e.content.AcceptProposal(ctx, a.author, a.e.threadID, propose(t, a), a.e.authorID, &a.e.newSess); err != nil {
			t.Fatalf("accept: %v", err)
		}
	}
	beside := func(t *testing.T, a answered) {
		t.Helper()
		yes := true
		if err := a.e.content.EditBlock(context.Background(), a.author, contentapp.EditBlockInput{
			ThreadID: a.e.threadID, BlockID: a.second, Version: 2, Beside: &yes,
		}); err != nil {
			t.Fatalf("beside: %v", err)
		}
	}
	restore := func(t *testing.T, a answered) {
		t.Helper()
		archive(t, a)
		if err := a.e.content.ToggleBlockArchive(context.Background(), a.author, a.e.threadID, a.second, false, 0, a.e.authorID, &a.e.newSess); err != nil {
			t.Fatalf("restore: %v", err)
		}
	}
	for name, gestures := range map[string][]func(*testing.T, answered){
		"archive only":      {archive},
		"edit then archive": {edit, archive},
		"archive then edit": {archive, edit},
		"move only":         {move},
		"question only":     {question},
		"ready only":        {},
		"beside only":       {beside},
		"archive, restore":  {restore},
		"accept a proposal": {accept},
	} {
		t.Run(name, func(t *testing.T) {
			a := setup(t)
			want := read(t, a, "")
			for _, gesture := range gestures {
				gesture(t, a)
			}
			if len(gestures) > 0 {
				if got := read(t, a, ""); got != want {
					t.Fatalf("the reader's view moved before delivery:\n%s\nwant\n%s", got, want)
				}
			}
			if out := post(t, a, a.deck+"/ready", nil); out["round"] != float64(2) {
				t.Fatalf("ready opens round 2: %v", out)
			}
			if got := read(t, a, "?round=1"); got != want {
				t.Fatalf("round 1 moved after delivery:\n%s\nwant\n%s", got, want)
			}
		})
	}
	verdict := func(t *testing.T, a answered, status string) (int, any) {
		t.Helper()
		_, body := a.e.do(t, http.MethodGet, a.base+a.deck, nil)
		blocks, _ := body["blocks"].([]any)
		for _, x := range blocks {
			if b, _ := x.(map[string]any); b["id"] == float64(a.second) {
				code, _ := a.e.do(t, http.MethodPost, fmt.Sprintf("%s/blocks/%d/status", a.base, a.second),
					map[string]any{"status": status, "version": b["version"]})
				return code, b["version"]
			}
		}
		t.Fatalf("panel not served: %v", body)
		return 0, nil
	}
	status := func(t *testing.T, a answered, query string) any {
		t.Helper()
		_, body := a.e.do(t, http.MethodGet, a.base+a.deck+query, nil)
		blocks, _ := body["blocks"].([]any)
		for _, x := range blocks {
			if b, _ := x.(map[string]any); b["id"] == float64(a.second) {
				return b["status"]
			}
		}
		t.Fatalf("panel not served: %v", body)
		return nil
	}
	choosesOnTheVersionRead := func(t *testing.T, a answered) {
		t.Helper()
		code, read := verdict(t, a, "discarded")
		if code >= 300 {
			t.Fatalf("verdict on the version read: %d", code)
		}
		current, err := a.e.content.GetDeck(context.Background(), a.author, a.e.threadID, a.deckID, false)
		if err != nil {
			t.Fatalf("deck: %v", err)
		}
		for _, b := range current.Blocks {
			if b.ID == a.second && domain.IsBlockDecided(b.Status) {
				t.Fatalf("version 2 took the choice on unseen content: %v", *b.Status)
			}
		}
		post(t, a, a.deck+"/ready", nil)
		if got := status(t, a, "?round=1"); got != "discarded" {
			t.Fatalf("version 1 has %v", got)
		}
		stale := fmt.Sprintf("%s/blocks/%d/status?round=2", a.base, a.second)
		if code, _ := a.e.do(t, http.MethodPost, stale, map[string]any{"status": "discarded", "version": read}); code != http.StatusConflict {
			t.Fatalf("verdict on version 2 from the former panel: %d", code)
		}
	}
	t.Run("the verdict is accepted after an agent moved the panel", func(t *testing.T) {
		a := setup(t)
		move(t, a)
		if code, _ := verdict(t, a, "kept"); code >= 300 {
			t.Fatalf("verdict after a move: %d", code)
		}
	})
	t.Run("a verdict after the choices changed stays on the version read", func(t *testing.T) {
		a := setup(t)
		asked := []json.RawMessage{}
		if err := a.e.content.EditBlock(context.Background(), a.author, contentapp.EditBlockInput{
			ThreadID: a.e.threadID, BlockID: a.second, Version: 2, Choices: &asked, AgentID: a.e.authorID, SessionID: &a.e.newSess,
			DecodeChoices: func([]json.RawMessage, string, string) ([]domain.DeckChoice, error) {
				return []domain.DeckChoice{{Key: "red", Label: "Red"}, {Key: "blue", Label: "Blue"}}, nil
			},
		}); err != nil {
			t.Fatalf("choices: %v", err)
		}
		choosesOnTheVersionRead(t, a)
	})
	t.Run("a verdict after an agent edited a content of the panel stays on the version read", func(t *testing.T) {
		a := setup(t)
		text := "More on two, rewritten"
		if err := a.e.content.EditBlock(context.Background(), a.author, contentapp.EditBlockInput{
			ThreadID: a.e.threadID, BlockID: a.more, Version: 1, Content: &text, AgentID: a.e.authorID, SessionID: &a.e.newSess,
		}); err != nil {
			t.Fatalf("edit the content: %v", err)
		}
		choosesOnTheVersionRead(t, a)
	})
	t.Run("what the reader does after sending shows at once and stays in the round", func(t *testing.T) {
		a := setup(t)
		ctx := context.Background()
		fixed := "One, fixed by the reader"
		if _, _, err := a.e.content.CorrectBlock(ctx, a.e.operator, contentapp.CorrectBlockInput{
			ThreadID: a.e.threadID, BlockID: a.first, HumanAgentID: a.e.humanID, Operation: "edit", Version: 1, Content: &fixed,
		}); err != nil {
			t.Fatalf("correct: %v", err)
		}
		deck, err := a.e.content.GetDeck(ctx, a.e.operator, a.e.threadID, a.deckID, false)
		if err != nil {
			t.Fatalf("deck: %v", err)
		}
		if _, err := a.e.content.AddDeckSection(ctx, a.e.operator, deck, a.e.threadID, a.e.humanID, "Notes", nil); err != nil {
			t.Fatalf("section: %v", err)
		}
		if _, _, err := a.e.content.AcceptProposal(ctx, a.e.operator, a.e.threadID, propose(t, a), a.e.humanID, nil); err != nil {
			t.Fatalf("accept: %v", err)
		}
		post(t, a, fmt.Sprintf("/blocks/%d/move", a.second), map[string]any{"after": 0, "version": 3})
		shown := read(t, a, "")
		for _, seen := range []string{fixed, "Two, accepted", "Notes"} {
			if !strings.Contains(shown, seen) {
				t.Fatalf("%q does not show:\n%s", seen, shown)
			}
		}
		_, body := a.e.do(t, http.MethodGet, a.base+a.deck, nil)
		if body["round"] != float64(1) || body["state"] != "reviewed" {
			t.Fatalf("the reader opened a round: %v, %v", body["round"], body["state"])
		}
		post(t, a, a.deck+"/ready", nil)
		if got := read(t, a, "?round=1"); got != shown {
			t.Fatalf("round 1 lost what the reader did:\n%s\nwant\n%s", got, shown)
		}
	})
	t.Run("a new document version keeps what the reader filed", func(t *testing.T) {
		a := setup(t)
		ctx := context.Background()
		doc, err := a.e.content.DepositDocument(ctx, a.author, a.e.threadID, contentapp.DepositDocumentInput{Title: "Plan", Content: "One"})
		if err != nil || doc.DeckID == nil {
			t.Fatalf("deposit: %v", err)
		}
		if _, err := a.e.pool.Exec(ctx, `UPDATE decks SET state = 'reviewed' WHERE id = $1`, *doc.DeckID); err != nil {
			t.Fatalf("answered: %v", err)
		}
		if _, err := a.e.pool.Exec(ctx, `INSERT INTO deck_reads (user_id, deck_id, seen_at, filed_at, dismissed_at)
			VALUES ($1, $2, $3, $3, $3)`, a.e.userID, *doc.DeckID, a.e.now); err != nil {
			t.Fatalf("filed: %v", err)
		}
		if _, err := a.e.content.ReplaceDocumentVersion(ctx, a.author, a.e.threadID, doc.ID, contentapp.ReplaceDocumentInput{Content: "Two"}); err != nil {
			t.Fatalf("version: %v", err)
		}
		var kept bool
		var state string
		if err := a.e.pool.QueryRow(ctx, `SELECT r.filed_at IS NOT NULL AND r.dismissed_at IS NOT NULL, d.state
			FROM decks d JOIN deck_reads r ON r.deck_id = d.id WHERE d.id = $1 AND r.user_id = $2`,
			*doc.DeckID, a.e.userID).Scan(&kept, &state); err != nil || !kept || state != "ready" {
			t.Fatalf("filing kept %v, state %s, %v", kept, state, err)
		}
	})
}
