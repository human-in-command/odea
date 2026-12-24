package content_test

import (
	"context"
	"net/http"
	"testing"
)

// A deck enters For You only while one of the threads the human sees it in is open: a
// closed origin must not hide an open thread, and a reopened thread brings the deck back.
func TestForYouDeckNeedsAnOpenThread(t *testing.T) {
	e := newWave4aEnv(t)
	ctx := context.Background()
	review := "to_review"
	deckID := e.seedDeck(t, "Waiting decision", "decide", "ready", "human")
	e.seedBlock(t, deckID, "Option A", &review)

	setState := func(threadID int64, state string) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, `UPDATE threads SET state = $2::text,
			closed_at = CASE WHEN $2::text = 'closed' THEN $3::timestamptz END WHERE id = $1`, threadID, state, e.now); err != nil {
			t.Fatalf("set thread %d %s: %v", threadID, state, err)
		}
	}
	check := func(when string, want bool) {
		t.Helper()
		code, payload := e.do(t, http.MethodGet, "/api/v3/ui/for-you", nil)
		if code != http.StatusOK {
			t.Fatalf("%s: for-you status = %d", when, code)
		}
		if got := idsOf(payload["decks"])[deckID]; got != want {
			t.Errorf("%s: deck in For You = %v, want %v", when, got, want)
		}
		if idsOf(payload["documents"])[deckID] {
			t.Errorf("%s: a decision never turns into a document to read", when)
		}
		code, inbox := e.do(t, http.MethodGet, "/api/v3/ui/documents?view=all", nil)
		if code != http.StatusOK || !idsOf(inbox["items"])[deckID] {
			t.Errorf("%s: the deck must stay in Documents (status %d)", when, code)
		}
	}

	setState(e.threadID, "closed")
	check("only thread closed", false)

	var other int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at)
		VALUES ('Attached elsewhere', $1, $2, 'open', 'personal', $3, $3) RETURNING id`, e.userID, e.authorID, e.now).Scan(&other); err != nil {
		t.Fatalf("seed second thread: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'edit', $3, $4)`, deckID, other, e.now, e.humanID); err != nil {
		t.Fatalf("attach deck to the second thread: %v", err)
	}
	check("origin closed, another open", true)

	setState(other, "closed")
	check("every thread closed", false)

	setState(e.threadID, "open")
	check("thread reopened", true)
}
