package content_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestDeckFiledWithUnsentRemarkIsAnswered(t *testing.T) {
	for _, way := range []string{"documents/file", "archive done"} {
		t.Run(way, func(t *testing.T) {
			e := newDocNotifyEnv(t)
			deckID := e.seedDeck(t, e.threadID, "Never sent", "decide", "human")
			e.seedBlock(t, e.threadID, deckID, "Option A", nil)
			path := "/api/v3/ui/threads/" + strconv.FormatInt(e.threadID, 10) + "/decks/" + strconv.FormatInt(deckID, 10)
			if code, out := e.do(t, http.MethodPost, path+"/remarks", map[string]any{"body": "rework this"}); code != http.StatusCreated {
				t.Fatalf("remark status=%d body=%v", code, out)
			}
			url, body := "/api/v3/ui/documents/file", map[string]any{"ids": []int64{deckID}}
			if way == "archive done" {
				url, body = path+"/archive", map[string]any{"done": true}
			}
			if code, out := e.do(t, http.MethodPost, url, body); code != http.StatusOK {
				t.Fatalf("file status=%d body=%v", code, out)
			}
			crumbs := e.breadcrumbsFor(t, e.authorID)
			if len(crumbs) == 0 {
				t.Fatal("the author got no signal")
			}
			if line := crumbs[len(crumbs)-1].Line; !strings.Contains(line, "finished with") || strings.Contains(line, "without answering") {
				t.Fatalf("signal = %q", line)
			}
		})
	}
}

func TestDeckStaysAnsweredWhileItsNextRoundIsADraft(t *testing.T) {
	e := newDocNotifyEnv(t)
	deckID, path := e.sendWithRemark(t, "Sent then reworked", "rework this")
	if _, err := e.pool.Exec(context.Background(), `UPDATE decks SET round = round + 1, state = 'draft' WHERE id = $1`, deckID); err != nil {
		t.Fatalf("open the next round: %v", err)
	}
	answered := func(step string) {
		t.Helper()
		code, out := e.do(t, http.MethodGet, path, nil)
		if code != http.StatusOK || out["answered"] != true {
			t.Fatalf("%s: status=%d answered=%v", step, code, out["answered"])
		}
	}
	answered("draft open")
	if code, out := e.do(t, http.MethodPost, "/api/v3/ui/documents/file", map[string]any{"ids": []int64{deckID}}); code != http.StatusOK {
		t.Fatalf("file status=%d body=%v", code, out)
	}
	answered("filed with the draft open")
}

func TestDeckOriginAnswerableIsSaidByTheScreenRouteOnly(t *testing.T) {
	e := newDocNotifyEnv(t)
	ctx := context.Background()
	var other int64
	if err := e.pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at)
		VALUES ('Attached', $1, $2, 'open', 'personal', $3, $3) RETURNING id
	`, e.userID, e.humanID, e.now).Scan(&other); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	deckID := e.seedDeck(t, e.threadID, "Brief", "read", "human")
	e.seedBlock(t, e.threadID, deckID, "Text", nil)
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'read', $3, $4)
	`, deckID, other, e.now, e.humanID); err != nil {
		t.Fatalf("attach: %v", err)
	}
	suffix := "/threads/" + strconv.FormatInt(other, 10) + "/decks/" + strconv.FormatInt(deckID, 10)
	code, out := e.do(t, http.MethodGet, "/api/v3/ui"+suffix, nil)
	if code != http.StatusOK || out["origin_answerable"] != true {
		t.Fatalf("screen route: status=%d origin_answerable=%v", code, out["origin_answerable"])
	}
	code, out = e.do(t, http.MethodGet, "/api/v3"+suffix, nil)
	if _, said := out["origin_answerable"]; code != http.StatusOK || said {
		t.Fatalf("public route: status=%d body=%v", code, out)
	}
}
