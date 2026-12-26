package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestListForYouHistoryEntriesDeckBlocksCountsDecisionPanelsOnlyPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var userID, machineID, agentID, threadID, deckID, readDeckID, rootDecisionID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('histdeck', 'Hist Deck', 'histdeck@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'hist-box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Deck counts', $1, $2, 'personal') RETURNING id`, userID, agentID)
	if _, err := pool.Exec(ctx, `INSERT INTO thread_members (thread_id, user_id) VALUES ($1, $2)`, threadID, userID); err != nil {
		t.Fatalf("seed thread_member: %v", err)
	}

	now := time.Now().UTC()
	seed(&deckID, `
		INSERT INTO decks (thread_id, title, owner_agent, nature, state, round, answered_round, reviewed_at, created_at)
		VALUES ($1, 'Mixed panels deck', $2, 'decide', 'reviewed', 1, 1, $3, $3)
		RETURNING id
	`, threadID, agentID, now)

	// 1 root decision panel (decided)
	seed(&rootDecisionID, `
		INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 1, 1, 'text', 'Decision panel', 'approved', '[{"key":"approved","label":"Approve"},{"key":"rejected","label":"Reject"}]'::jsonb, 1, $3, $3, $3, $4, $4)
		RETURNING id
	`, deckID, threadID, agentID, now)

	// 3 informative root blocks (empty choices: "to read" only), 1 section, and 1 child block inside the panel.
	for pos, query := range []string{
		`INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
		 VALUES ($1, $2, $3, 1, 'text', 'Info 1', NULL, '[]'::jsonb, 1, $4, $4, $4, $5, $5)`,
		`INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
		 VALUES ($1, $2, $3, 1, 'text', 'Info 2', 'seen', '[]'::jsonb, 1, $4, $4, $4, $5, $5)`,
		`INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
		 VALUES ($1, $2, $3, 1, 'text', 'Info 3', NULL, '[]'::jsonb, 1, $4, $4, $4, $5, $5)`,
		`INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
		 VALUES ($1, $2, $3, 1, 'section', 'Section', NULL, NULL, 1, $4, $4, $4, $5, $5)`,
	} {
		if _, err := pool.Exec(ctx, query, deckID, threadID, pos+2, agentID, now); err != nil {
			t.Fatalf("seed informative/section block %d: %v", pos, err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, panel_id, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 10, 1, 'text', 'Child', 'approved', '[{"key":"approved","label":"Approve"},{"key":"rejected","label":"Reject"}]'::jsonb, $3, 1, $4, $4, $4, $5, $5)
	`, deckID, threadID, rootDecisionID, agentID, now); err != nil {
		t.Fatalf("seed child block: %v", err)
	}

	// Read-only deck with 2 blocks (no decision panels): total and decided must both be 0.
	seed(&readDeckID, `
		INSERT INTO decks (thread_id, title, owner_agent, nature, state, round, created_at)
		VALUES ($1, 'Read-only deck', $2, 'read', 'ready', 1, $3)
		RETURNING id
	`, threadID, agentID, now)
	if _, err := pool.Exec(ctx, `INSERT INTO deck_reads (deck_id, user_id, filed_at) VALUES ($1, $2, $3)`, readDeckID, userID, now); err != nil {
		t.Fatalf("seed deck_reads: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 1, 1, 'text', 'Read note', NULL, '[]'::jsonb, 1, $3, $3, $3, $4, $4)
	`, readDeckID, threadID, agentID, now); err != nil {
		t.Fatalf("seed read-only block: %v", err)
	}

	entries, err := postgres.NewUIRepo(pool).ListForYouHistoryEntries(ctx, userID, false, 50, now)
	if err != nil {
		t.Fatalf("ListForYouHistoryEntries: %v", err)
	}
	byID := map[int64]int{}
	byDecided := map[int64]int{}
	for _, e := range entries {
		if e.Kind != apiv3.ForYouHistoryKindDeck {
			continue
		}
		byID[e.ID] = e.DeckBlocksTotal
		byDecided[e.ID] = e.DeckBlocksDecided
	}
	if byID[deckID] != 1 || byDecided[deckID] != 1 {
		t.Fatalf("mixed deck counts = %d/%d, want 1/1", byDecided[deckID], byID[deckID])
	}
	if byID[readDeckID] != 0 || byDecided[readDeckID] != 0 {
		t.Fatalf("read-only deck counts = %d/%d, want 0/0", byDecided[readDeckID], byID[readDeckID])
	}
}
