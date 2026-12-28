package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
)

func TestSingleSourcesMigration000114(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000114_")); err != nil {
		t.Fatalf("migrate pre-000114: %v", err)
	}

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	first, latest := now.Add(-2*time.Hour), now.Add(-time.Minute)
	one := func(query string, args ...any) int64 {
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %s: %v", query, err)
		}
	}

	userID := one(`INSERT INTO users (login, display_name, email) VALUES ('owner-sources', 'Owner', 'owner-sources@example.test') RETURNING id`)
	machineID := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'devbox', 'machine') RETURNING id`, userID)
	agentID := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'ai', 'worker', 'example') RETURNING id`, machineID)

	session := func(code string, deliverer *string, at *time.Time) int64 {
		return one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, deliverer, deliverer_at)
			VALUES ($1, $2, 'cli', 'push', $3, $3, $4, $5) RETURNING id`, agentID, code, first, deliverer, at)
	}
	connector := "connector"
	claimed := session("s0001", &connector, &latest)
	columnOnly := session("s0002", &connector, &latest)
	rowOnly := session("s0003", nil, nil)
	ended := session("s0004", &connector, &latest)
	exec(`UPDATE sessions SET ended_at = $2, end_reason = 'expired' WHERE id = $1`, ended, now)
	for _, id := range []int64{claimed, rowOnly} {
		exec(`INSERT INTO session_deliverers (session_id, machine_id, deliverer, claimed_at, heartbeat_at)
			VALUES ($1, $2, 'connector', $3, $3)`, id, machineID, first)
	}

	threadID := one(`INSERT INTO threads (subject, owner_user_id, created_by, state, scope, created_at, last_activity_at)
		VALUES ('Single sources', $1, $2, 'open', 'personal', $3, $3) RETURNING id`, userID, agentID, now)
	deck := func(title string) int64 {
		return one(`INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, $2, $3) RETURNING id`, threadID, title, agentID)
	}
	deckOnly, both := deck("Pinned on the deck"), deck("Pinned on both")
	exec(`UPDATE decks SET pinned_at = $2, pinned_by = 'alice' WHERE id = $1`, deckOnly, first)
	exec(`UPDATE decks SET pinned_at = $2, pinned_by = 'alice' WHERE id = $1`, both, first)
	exec(`UPDATE deck_threads SET pinned_at = $2, pinned_by = 'bob' WHERE deck_id = $1`, both, latest)

	message := func() int64 {
		return one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content)
			VALUES ($1, $2, 'message', $3, 'file') RETURNING id`, threadID, userID, agentID)
	}
	attachment := func(messageID *int64, name string) int64 {
		return one(`INSERT INTO attachments (thread_id, message_id, name, content_type, size_bytes, sha256, object_key, created_by)
			VALUES ($1, $2, $3, 'image/png', 1, repeat('a', 64), 'obj/' || $3, $4) RETURNING id`, threadID, messageID, name, agentID)
	}
	linkedMsg, unlinkedMsg := message(), message()
	sent := attachment(nil, "sent.png")
	linked := attachment(&linkedMsg, "linked.png")
	unlinked := attachment(&unlinkedMsg, "unlinked.png")
	exec(`INSERT INTO message_files (message_id, attachment_id, position) VALUES ($1, $2, 1)`, linkedMsg, linked)
	exec(`INSERT INTO message_files (message_id, attachment_id, position) VALUES ($1, $2, 1)`, unlinkedMsg, sent)

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	deliverer := func(sessionID int64) (claimedAt, renewedAt time.Time) {
		if err := pool.QueryRow(ctx, `SELECT claimed_at, renewed_at FROM session_deliverers WHERE session_id = $1`, sessionID).Scan(&claimedAt, &renewedAt); err != nil {
			t.Fatalf("deliverer of session %d: %v", sessionID, err)
		}
		return claimedAt, renewedAt
	}
	for _, c := range []struct {
		session          int64
		claimed, renewed time.Time
	}{{claimed, first, latest}, {columnOnly, latest, latest}, {rowOnly, first, first}} {
		if claimedAt, renewedAt := deliverer(c.session); !claimedAt.Equal(c.claimed) || !renewedAt.Equal(c.renewed) {
			t.Errorf("session %d: claimed %v renewed %v, want %v and %v", c.session, claimedAt, renewedAt, c.claimed, c.renewed)
		}
	}

	var endedRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM session_deliverers WHERE session_id = $1`, ended).Scan(&endedRows); err != nil || endedRows != 0 {
		t.Errorf("ended session: %d deliverer rows, err = %v; want none", endedRows, err)
	}

	pin := func(deckID int64) (at *time.Time, by *string) {
		if err := pool.QueryRow(ctx, `SELECT pinned_at, pinned_by FROM deck_threads WHERE deck_id = $1`, deckID).Scan(&at, &by); err != nil {
			t.Fatalf("pin of deck %d: %v", deckID, err)
		}
		return at, by
	}
	if at, by := pin(deckOnly); at == nil || !at.Equal(first) || by == nil || *by != "alice" {
		t.Errorf("deck pin = %v %v, want it moved to the link", at, by)
	}
	if at, by := pin(both); at == nil || !at.Equal(latest) || by == nil || *by != "bob" {
		t.Errorf("link pin = %v %v, want it kept", at, by)
	}

	link := func(messageID, attachmentID int64) (position int, upload bool) {
		if err := pool.QueryRow(ctx, `SELECT position, upload FROM message_files WHERE message_id = $1 AND attachment_id = $2`, messageID, attachmentID).Scan(&position, &upload); err != nil {
			t.Fatalf("link (%d, %d): %v", messageID, attachmentID, err)
		}
		return position, upload
	}
	for _, c := range []struct {
		message, attachment int64
		position            int
		upload              bool
	}{{linkedMsg, linked, 1, true}, {unlinkedMsg, unlinked, 2, true}, {unlinkedMsg, sent, 1, false}} {
		if position, upload := link(c.message, c.attachment); position != c.position || upload != c.upload {
			t.Errorf("link (%d, %d): position %d upload %v, want %d and %v", c.message, c.attachment, position, upload, c.position, c.upload)
		}
	}
	att, err := postgres.NewContentRepo(pool).GetAttachment(ctx, threadID, unlinked)
	if err != nil || att.MessageID == nil || *att.MessageID != unlinkedMsg {
		t.Errorf("attachment message = %v, err = %v; want %d", att.MessageID, err, unlinkedMsg)
	}

	exec(`DELETE FROM session_deliverers WHERE session_id = $1`, columnOnly)
	exec(`UPDATE deck_threads SET pinned_at = NULL, pinned_by = NULL WHERE deck_id = $1`, deckOnly)
	if err := postgres.ConsolidateRetiredColumns(ctx, pool); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var revived, retired int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM session_deliverers WHERE session_id = $1)
		     + (SELECT count(*) FROM deck_threads WHERE deck_id = $2 AND pinned_at IS NOT NULL),
		       (SELECT count(*) FROM sessions WHERE deliverer IS NOT NULL OR deliverer_at IS NOT NULL)
		     + (SELECT count(*) FROM decks WHERE pinned_at IS NOT NULL OR pinned_by IS NOT NULL)
	`, columnOnly, deckOnly).Scan(&revived, &retired); err != nil || revived != 0 || retired != 0 {
		t.Fatalf("revived = %d, retired values left = %d, err = %v", revived, retired, err)
	}
}
