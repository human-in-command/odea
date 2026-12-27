package content_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func listedDeck(list any, deckID int64) map[string]any {
	arr, _ := list.([]any)
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok && m["id"] == float64(deckID) {
			return m
		}
	}
	return nil
}

func (env *wave4aEnv) expectReader(t *testing.T, when, path, key string, deckID int64, state string, remaining int) {
	t.Helper()
	code, payload := env.do(t, http.MethodGet, path, nil)
	reader, _ := listedDeck(payload[key], deckID)["reader"].(map[string]any)
	if code != http.StatusOK || reader["state"] != state || reader["remaining"] != float64(remaining) {
		t.Errorf("%s: %s status %d, reader %v, want %s with %d remaining", when, path, code, reader, state, remaining)
	}
}

func TestDeckFiledWithoutAnAnswerThenTakenOutIsToAnswerAgain(t *testing.T) {
	env := newWave4aEnv(t)
	review := "to_review"
	deckID := env.seedDeck(t, "Waiting decision", "decide", "ready", "human")
	blockID := env.seedBlock(t, deckID, "Option A", &review)
	if _, err := env.pool.Exec(context.Background(), `UPDATE blocks SET choices = '[{"key":"kept","label":"Keep"},{"key":"discarded","label":"Discard"}]'::jsonb WHERE id = $1`, blockID); err != nil {
		t.Fatalf("offer a choice: %v", err)
	}
	gesture := func(name string) {
		t.Helper()
		if code, out := env.do(t, http.MethodPost, "/api/v3/ui/documents/"+name, map[string]any{"ids": []int64{deckID}}); code != http.StatusOK {
			t.Fatalf("%s status=%d body=%v", name, code, out)
		}
	}

	gesture("file")
	env.expectReader(t, "filed", "/api/v3/ui/documents?view=filed", "items", deckID, "filed", 0)
	if _, payload := env.do(t, http.MethodGet, "/api/v3/ui/for-you", nil); listedDeck(payload["decks"], deckID) != nil {
		t.Error("a filed deck stays out of For You")
	}

	gesture("unfile")
	for _, view := range []string{"for_me", "to_decide"} {
		env.expectReader(t, "taken out", "/api/v3/ui/documents?view="+view, "items", deckID, "to_answer", 1)
	}
	env.expectReader(t, "taken out", "/api/v3/ui/for-you", "decks", deckID, "to_answer", 1)
}

func TestADeckIsFiledAutomaticallyOnlyWhenEveryThreadIsClosed(t *testing.T) {
	env := newWave4aEnv(t)
	ctx := context.Background()
	deckID := env.seedDeck(t, "Brief", "read", "ready", "human")
	longAgo := env.now.Add(-5 * 24 * time.Hour)
	closeThread := func(threadID int64, at time.Time) {
		t.Helper()
		if _, err := env.pool.Exec(ctx, `UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = $1`, threadID, at); err != nil {
			t.Fatalf("close thread %d: %v", threadID, err)
		}
	}
	var other int64
	if err := env.pool.QueryRow(ctx, `INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at)
		VALUES ('Attached elsewhere', $1, $2, 'open', 'personal', $3, $3) RETURNING id`, env.userID, env.authorID, env.now).Scan(&other); err != nil {
		t.Fatalf("seed second thread: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'edit', $3, $4)`, deckID, other, env.now, env.humanID); err != nil {
		t.Fatalf("attach deck to the second thread: %v", err)
	}
	paths := []string{
		"/api/v3/ui/documents?view=all&thread_id=" + strconv.FormatInt(env.threadID, 10),
		"/api/v3/ui/documents?view=all",
	}
	expect := func(when, state string) {
		t.Helper()
		for _, path := range paths {
			env.expectReader(t, when, path, "items", deckID, state, 0)
		}
	}

	closeThread(env.threadID, longAgo)
	expect("one thread open", "to_read")
	closeThread(other, env.now.Add(-time.Hour))
	expect("last thread closed recently", "to_read")
	closeThread(other, longAgo)
	expect("every thread closed long ago", "filed")
}
