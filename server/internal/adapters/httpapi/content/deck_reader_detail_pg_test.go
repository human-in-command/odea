package content_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

type readerDeck struct {
	env    *wave4aEnv
	deckID int64
	panel  int64
	base   string
	deck   string
	author domain.Actor
}

func newReaderDeck(t *testing.T) readerDeck {
	t.Helper()
	env := newWave4aEnv(t)
	deckID := env.seedDeck(t, "Colours", "decide", "ready", "human")
	block, err := env.content.AddBlock(context.Background(), env.operator, env.threadID, deckID,
		contentapp.AddBlockInput{Type: "text", Content: "One", Choices: domain.DefaultDeckChoices()})
	if err != nil {
		t.Fatalf("add panel: %v", err)
	}
	return readerDeck{
		env: env, deckID: deckID, panel: block.ID,
		base:   fmt.Sprintf("/api/v3/ui/threads/%d", env.threadID),
		deck:   fmt.Sprintf("/decks/%d", deckID),
		author: domain.Actor{Kind: domain.ActorSession, UserID: env.userID, AgentID: env.authorID, SessionID: env.newSess, AgentName: "author", MachineName: "laptop"},
	}
}

func (d readerDeck) call(t *testing.T, method, path string, body map[string]any) map[string]any {
	t.Helper()
	var sent any
	if body != nil {
		sent = body
	}
	d.env.clock.Advance(time.Second)
	code, out := d.env.do(t, method, path, sent)
	if code >= 300 {
		t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

func (d readerDeck) expect(t *testing.T, when string, out map[string]any, state string, remaining int, unsent bool) {
	t.Helper()
	reader, _ := out["reader"].(map[string]any)
	if reader["state"] != state || reader["remaining"] != float64(remaining) || reader["unsent"] != unsent {
		t.Errorf("%s: reader %v, want %s, %d remaining, unsent %t", when, reader, state, remaining, unsent)
	}
}

func (d readerDeck) read(t *testing.T) map[string]any {
	t.Helper()
	return d.call(t, http.MethodGet, d.base+d.deck, nil)
}

func (d readerDeck) send(t *testing.T) map[string]any {
	t.Helper()
	return d.call(t, http.MethodPost, d.base+d.deck+"/feedback", map[string]any{"action": "send"})
}

func (d readerDeck) choose(t *testing.T, query, status string) map[string]any {
	t.Helper()
	return d.call(t, http.MethodPost, fmt.Sprintf("%s/blocks/%d/status%s", d.base, d.panel, query), map[string]any{"status": status})
}

func TestEveryAnswerGestureReturnsTheReaderStateAfterItsWrite(t *testing.T) {
	colours := newReaderDeck(t)
	colours.expect(t, "never answered", colours.read(t), "to_answer", 1, true)
	inThread := colours.call(t, http.MethodGet, colours.base+"/decks", nil)
	colours.env.expectReader(t, "thread list", colours.base+"/decks", "items", colours.deckID, "to_answer", 1)
	colours.env.expectReader(t, "documents", "/api/v3/ui/documents?view=all", "items", colours.deckID, "to_answer", 1)
	if reader, _ := listedDeck(inThread["items"], colours.deckID)["reader"].(map[string]any); reader["unsent"] != nil {
		t.Errorf("a list returns no unsent: %v", reader)
	}

	colours.expect(t, "choice", colours.choose(t, "", "kept"), "to_answer", 0, true)
	colours.expect(t, "read after the choice", colours.read(t), "to_answer", 0, true)
	sent := colours.send(t)
	colours.expect(t, "send", sent, "answered", 0, false)
	colours.expect(t, "read after the send", colours.read(t), "answered", 0, false)
	if again := colours.send(t); sent["already_sent"] != false || again["already_sent"] != true {
		t.Errorf("already_sent: first %v, second %v", sent["already_sent"], again["already_sent"])
	}

	colours.expect(t, "changed choice", colours.choose(t, "", "discarded"), "answered", 0, true)
	colours.expect(t, "send of the change", colours.send(t), "answered", 0, false)
	verdicts := colours.call(t, http.MethodPost, colours.base+colours.deck+"/verdicts",
		map[string]any{"verdicts": []map[string]any{{"block_id": colours.panel, "status": "kept"}}})
	colours.expect(t, "grouped verdict", verdicts, "answered", 0, true)
	colours.send(t)
	remark := colours.call(t, http.MethodPost, fmt.Sprintf("%s/blocks/%d/remarks", colours.base, colours.panel), map[string]any{"body": "Warmer"})
	colours.expect(t, "panel remark", remark, "answered", 0, true)
	colours.send(t)
	global := colours.call(t, http.MethodPost, colours.base+colours.deck+"/remarks", map[string]any{"body": "Overall fine"})
	colours.expect(t, "deck remark", global, "answered", 0, true)
	if out := colours.send(t); out["already_sent"] != false {
		t.Errorf("a send with unsent true posts: %v", out)
	}
}

func TestThePublicDeckRoutesReturnNoReader(t *testing.T) {
	colours := newReaderDeck(t)
	public := fmt.Sprintf("/api/v3/threads/%d", colours.env.threadID)
	outs := []map[string]any{
		colours.call(t, http.MethodGet, public+colours.deck, nil),
		colours.call(t, http.MethodPost, fmt.Sprintf("%s/blocks/%d/status", public, colours.panel), map[string]any{"status": "kept"}),
		colours.call(t, http.MethodPost, fmt.Sprintf("%s/blocks/%d/remarks", public, colours.panel), map[string]any{"body": "Warmer"}),
		colours.call(t, http.MethodPost, public+colours.deck+"/remarks", map[string]any{"body": "Overall fine"}),
	}
	list := colours.call(t, http.MethodGet, public+"/decks", nil)
	outs = append(outs, listedDeck(list["items"], colours.deckID))
	for i, out := range outs {
		if _, found := out["reader"]; found || out == nil {
			t.Errorf("public answer %d: %v", i, out)
		}
	}
}

func TestAChoiceOnAnOlderVersionReturnsTheStateOfThatVersion(t *testing.T) {
	colours := newReaderDeck(t)
	colours.choose(t, "", "kept")
	colours.send(t)
	if _, err := colours.env.content.AddBlock(context.Background(), colours.author, colours.env.threadID, colours.deckID,
		contentapp.AddBlockInput{Type: "text", Content: "Two", Choices: domain.DefaultDeckChoices()}); err != nil {
		t.Fatalf("add panel: %v", err)
	}
	colours.call(t, http.MethodPost, colours.base+colours.deck+"/ready", nil)
	colours.expect(t, "version 2 delivered", colours.read(t), "to_answer", 1, true)
	colours.expect(t, "choice on version 1", colours.choose(t, "?round=1", "discarded"), "to_answer", 0, true)
}

func TestARemarkFromAReadOnlyThreadDoesNotAnswerTheDeck(t *testing.T) {
	colours := newReaderDeck(t)
	ctx := context.Background()
	var other int64
	if err := colours.env.pool.QueryRow(ctx, `INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at)
		VALUES ('Attached elsewhere', $1, $2, 'open', 'personal', $3, $3) RETURNING id`, colours.env.userID, colours.env.authorID, colours.env.now).Scan(&other); err != nil {
		t.Fatalf("seed second thread: %v", err)
	}
	if _, err := colours.env.pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'read', $3, $4)`, colours.deckID, other, colours.env.now, colours.env.humanID); err != nil {
		t.Fatalf("attach deck to the second thread: %v", err)
	}
	colours.call(t, http.MethodPost, fmt.Sprintf("/api/v3/ui/threads/%d%s/remarks", other, colours.deck), map[string]any{"body": "Seen from here"})
	colours.expect(t, "origin thread", colours.read(t), "to_answer", 1, true)
	if out := colours.send(t); out["already_sent"] != false {
		t.Errorf("an empty send from the origin still posts: %v", out)
	}
}

func TestADeckFiledThenCommentedByItsAuthorCanBeTakenOut(t *testing.T) {
	colours := newReaderDeck(t)
	ids := map[string]any{"ids": []int64{colours.deckID}}
	written := func(what string, out map[string]any, state, reader string) {
		t.Helper()
		documents, _ := out["documents"].([]any)
		if len(documents) != 1 {
			t.Fatalf("%s returns the document read after the write: %v", what, out)
		}
		document, _ := documents[0].(map[string]any)
		read, _ := document["reader"].(map[string]any)
		if document["state"] != state || read["state"] != reader {
			t.Errorf("%s: state %v, reader %v, want %s and %s", what, document["state"], read, state, reader)
		}
	}
	written("filing", colours.call(t, http.MethodPost, "/api/v3/ui/documents/file", ids), "filed", "filed")
	colours.env.clock.Advance(time.Second)
	if _, _, err := colours.env.content.AddBlockRemark(context.Background(), colours.author, colours.env.threadID, colours.panel,
		contentapp.AddBlockRemarkInput{Body: "Any thought?"}); err != nil {
		t.Fatalf("author remark: %v", err)
	}
	colours.env.expectReader(t, "commented", "/api/v3/ui/documents?view=filed", "items", colours.deckID, "filed", 0)
	out := colours.call(t, http.MethodPost, "/api/v3/ui/documents/unfile", ids)
	if done, _ := out["done"].([]any); len(done) != 1 {
		t.Fatalf("taking out: %v", out)
	}
	written("taking out", out, "new", "to_answer")
	colours.env.expectReader(t, "taken out", "/api/v3/ui/documents?view=to_decide", "items", colours.deckID, "to_answer", 1)
}

func TestAnArchivedThreadDoesNotChangeWhetherAClosedDeckIsFiled(t *testing.T) {
	colours := newReaderDeck(t)
	ctx := context.Background()
	longAgo := colours.env.now.Add(-5 * 24 * time.Hour)
	var other int64
	if err := colours.env.pool.QueryRow(ctx, `INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at, closed_at)
		VALUES ('Closed elsewhere', $1, $2, 'closed', 'personal', $3, $3, $4) RETURNING id`, colours.env.userID, colours.env.authorID, colours.env.now, longAgo).Scan(&other); err != nil {
		t.Fatalf("seed closed thread: %v", err)
	}
	if _, err := colours.env.pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'edit', $3, $4)`, colours.deckID, other, colours.env.now, colours.env.humanID); err != nil {
		t.Fatalf("attach deck to the closed thread: %v", err)
	}
	if _, err := colours.env.pool.Exec(ctx, `UPDATE threads SET state = 'archived' WHERE id = $1`, colours.env.threadID); err != nil {
		t.Fatalf("archive the origin thread: %v", err)
	}
	colours.env.expectReader(t, "documents", "/api/v3/ui/documents?view=filed", "items", colours.deckID, "filed", 0)
	colours.expect(t, "detail", colours.read(t), "filed", 0, false)
}

func TestASendFromAnOlderVersionWaitsForTheReaderToKeepIt(t *testing.T) {
	colours := newReaderDeck(t)
	colours.choose(t, "", "kept")
	colours.send(t)
	if _, err := colours.env.content.AddBlock(context.Background(), colours.author, colours.env.threadID, colours.deckID,
		contentapp.AddBlockInput{Type: "text", Content: "Two", Choices: domain.DefaultDeckChoices()}); err != nil {
		t.Fatalf("add panel: %v", err)
	}
	colours.call(t, http.MethodPost, colours.base+colours.deck+"/ready", nil)
	for _, gesture := range []struct {
		path string
		body map[string]any
	}{
		{colours.deck + "/remarks", map[string]any{"body": "Overall fine"}},
		{fmt.Sprintf("/blocks/%d/remarks", colours.panel), map[string]any{"body": "Warmer"}},
		{colours.deck + "/feedback", map[string]any{"action": "send"}},
	} {
		url := colours.base + gesture.path + "?round=1"
		if code, out := colours.env.do(t, http.MethodPost, url, gesture.body); code != http.StatusConflict || out["error"] != "newer_version_ready" {
			t.Errorf("%s on version 1: %d %v", gesture.path, code, out)
		}
		if code, out := colours.env.do(t, http.MethodPost, url+"&keep_version=true", gesture.body); code >= 300 {
			t.Errorf("%s kept on version 1: %d %v", gesture.path, code, out)
		}
	}
	colours.call(t, http.MethodPost, colours.base+colours.deck+"/remarks?round=2", map[string]any{"body": "Fine now"})
}
