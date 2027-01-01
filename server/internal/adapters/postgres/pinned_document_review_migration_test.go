package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestPinnedDocumentReviewMigration000137(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000137_")); err != nil {
		t.Fatalf("migrate pre-000137: %v", err)
	}

	var userID, machineID, agentID, threadID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@odea.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'alice-dev', 'demo') RETURNING id`, machineID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Pins', $1, $2, 'personal') RETURNING id`, userID, agentID)

	pinnedAt := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	editedLater := pinnedAt.Add(48 * time.Hour)
	editedEarlier := pinnedAt.Add(-48 * time.Hour)

	newDeck := func(title string, pin *time.Time, blockAt *time.Time) int64 {
		t.Helper()
		var deckID int64
		seed(&deckID, `INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, $2, $3) RETURNING id`, threadID, title, agentID)
		if _, err := pool.Exec(ctx, `
			INSERT INTO deck_threads (deck_id, thread_id, is_origin, pinned_at) VALUES ($1, $2, TRUE, $3)
			ON CONFLICT (deck_id, thread_id) DO UPDATE SET pinned_at = EXCLUDED.pinned_at
		`, deckID, threadID, pin); err != nil {
			t.Fatalf("seed link of %s: %v", title, err)
		}
		if blockAt != nil {
			if _, err := pool.Exec(ctx, `
				INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by, updated_at)
				VALUES ($1, $2, 1, 'text', 'body', 1, $3, $3, $3, $4)
			`, deckID, threadID, agentID, *blockAt); err != nil {
				t.Fatalf("seed block of %s: %v", title, err)
			}
		}
		return deckID
	}
	edited := newDeck("Edited after pin", &pinnedAt, &editedLater)
	olderBody := newDeck("Pinned after edit", &pinnedAt, &editedEarlier)
	empty := newDeck("No block", &pinnedAt, nil)
	unpinned := newDeck("Unpinned", nil, &editedLater)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000137: %v", err)
	}

	reviewedAt := func(deckID int64) *time.Time {
		t.Helper()
		var got *time.Time
		if err := pool.QueryRow(ctx, `SELECT reviewed_at FROM deck_threads WHERE deck_id = $1 AND thread_id = $2`, deckID, threadID).Scan(&got); err != nil {
			t.Fatalf("read reviewed_at of deck %d: %v", deckID, err)
		}
		return got
	}
	for deckID, want := range map[int64]time.Time{edited: editedLater, olderBody: pinnedAt, empty: pinnedAt} {
		if got := reviewedAt(deckID); got == nil || !got.Equal(want) {
			t.Fatalf("deck %d reviewed_at = %v, want %v", deckID, got, want)
		}
	}
	if got := reviewedAt(unpinned); got != nil {
		t.Fatalf("unpinned deck reviewed_at = %v, want NULL", got)
	}

	confirmedAt := editedLater.Add(time.Hour)
	if err := postgres.NewContentRepo(pool).SetDeckReviewedForThread(ctx, empty, threadID, confirmedAt); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000137_pinned_document_review.sql")
	if err != nil {
		t.Fatalf("read 000137: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000137: %v", err)
	}

	docs, err := postgres.NewMessagingRepo(pool).ListPinnedDocFreshness(ctx, threadID, 0, 0)
	if err != nil || len(docs) != 3 {
		t.Fatalf("ListPinnedDocFreshness = %+v, err=%v", docs, err)
	}
	wantSince := map[int64]time.Time{edited: editedLater, olderBody: pinnedAt, empty: confirmedAt}
	for _, doc := range docs {
		if got := doc.FreshSince(); !got.Equal(wantSince[doc.DeckID]) {
			t.Fatalf("deck %d fresh since %v, want %v", doc.DeckID, got, wantSince[doc.DeckID])
		}
	}
}
