package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestForYouHistoryDeckOutcomeMatchesDocumentPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	var userID, machineID, agentID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('histrule', 'Hist Rule', 'histrule@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'rule-box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)

	now := time.Now().UTC()
	openThread := new(int64)
	seed(openThread, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Open thread', $1, $2, 'personal') RETURNING id`, userID, agentID)
	closedThread := new(int64)
	seed(closedThread, `INSERT INTO threads (subject, owner_user_id, created_by, scope, state, closed_at, closed_reason)
		VALUES ('Closed thread', $1, $2, 'personal', 'closed', $3, 'cold') RETURNING id`, userID, agentID, now)

	type deckCase struct {
		name          string
		state         string
		round         int
		answeredRound *int
		closed        bool
		filed         bool
		readAnswered  *int
		taken         bool
		wantAnswered  bool
		wantOutcome   apiv3.ForYouHistoryOutcome
		wantMine      bool
	}
	one := 1
	cases := []deckCase{
		{name: "reviewed, answered", state: "reviewed", round: 1, answeredRound: &one, readAnswered: &one, taken: true,
			wantAnswered: true, wantOutcome: apiv3.ForYouHistoryOutcomeAnswered, wantMine: true},
		{name: "reviewed, not answered", state: "reviewed", round: 1, taken: false,
			wantAnswered: false, wantOutcome: apiv3.ForYouHistoryOutcomeSeen},
		{name: "ready with an answer left, thread closed", state: "ready", round: 1, answeredRound: &one, closed: true, taken: true,
			wantAnswered: false, wantOutcome: apiv3.ForYouHistoryOutcomeExpired},
		{name: "draft round 1 with an answer left, filed", state: "draft", round: 1, answeredRound: &one, filed: true, taken: false,
			wantAnswered: false, wantOutcome: apiv3.ForYouHistoryOutcomeSeen, wantMine: true},
		{name: "draft round 2 answering round 1", state: "draft", round: 2, answeredRound: &one, taken: false,
			wantAnswered: true, wantOutcome: apiv3.ForYouHistoryOutcomeAnswered},
	}

	type seeded struct {
		id int64
		deckCase
	}
	var decks []seeded
	for _, tc := range cases {
		thread := *openThread
		if tc.closed {
			thread = *closedThread
		}
		var deckID int64
		seed(&deckID, `
			INSERT INTO decks (thread_id, title, owner_agent, nature, state, round, answered_round, reviewed_at, ready_at, created_at)
			VALUES ($1, $2, $3, 'decide', $4, $5, $6, CASE WHEN $4 = 'reviewed' THEN $7::timestamptz END, $7, $7)
			RETURNING id
		`, thread, tc.name, agentID, tc.state, tc.round, tc.answeredRound, now)

		status := "to_review"
		if tc.taken {
			status = "approved"
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
			VALUES ($1, $2, 1, 1, 'text', 'Decision', $3, '[{"key":"approved","label":"Approve"},{"key":"rejected","label":"Reject"}]'::jsonb, 1, $4, $4, $4, $5, $5)
		`, deckID, thread, status, agentID, now); err != nil {
			t.Fatalf("seed decision block of %q: %v", tc.name, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, choices, version, created_by, owner_agent, updated_by, created_at, updated_at)
			VALUES ($1, $2, 2, 1, 'text', '# Part one', NULL, NULL, 1, $3, $3, $3, $4, $4)
		`, deckID, thread, agentID, now); err != nil {
			t.Fatalf("seed heading of %q: %v", tc.name, err)
		}
		if tc.filed || tc.readAnswered != nil {
			if _, err := pool.Exec(ctx, `
				INSERT INTO deck_reads (user_id, deck_id, filed_at, answered_round)
				VALUES ($1, $2, CASE WHEN $3 THEN $4::timestamptz END, $5)
			`, userID, deckID, tc.filed, now, tc.readAnswered); err != nil {
				t.Fatalf("seed deck_reads of %q: %v", tc.name, err)
			}
		}
		decks = append(decks, seeded{id: deckID, deckCase: tc})
	}

	ids := make([]int64, 0, len(decks))
	for _, dk := range decks {
		ids = append(ids, dk.id)
	}
	documentAnswered, err := postgres.NewContentRepo(pool).AnsweredDecks(ctx, ids)
	if err != nil {
		t.Fatalf("AnsweredDecks: %v", err)
	}

	entries, err := postgres.NewUIRepo(pool).ListForYouHistoryEntries(ctx, userID, false, 50, now)
	if err != nil {
		t.Fatalf("ListForYouHistoryEntries: %v", err)
	}
	byID := map[int64]int{}
	for i, entry := range entries {
		if entry.Kind == apiv3.ForYouHistoryKindDeck {
			byID[entry.ID] = i
		}
	}
	for _, dk := range decks {
		idx, ok := byID[dk.id]
		if !ok {
			t.Errorf("%s: deck %d missing from the history", dk.name, dk.id)
			continue
		}
		entry := entries[idx]
		if documentAnswered[dk.id] != dk.wantAnswered {
			t.Errorf("%s: document answered = %v, want %v", dk.name, documentAnswered[dk.id], dk.wantAnswered)
		}
		if (entry.Outcome == apiv3.ForYouHistoryOutcomeAnswered) != documentAnswered[dk.id] {
			t.Errorf("%s: history outcome %q disagrees with the document (answered = %v)", dk.name, entry.Outcome, documentAnswered[dk.id])
		}
		if entry.Outcome != dk.wantOutcome {
			t.Errorf("%s: history outcome = %q, want %q", dk.name, entry.Outcome, dk.wantOutcome)
		}
		if entry.DecidedByMe != dk.wantMine {
			t.Errorf("%s: decided by me = %v, want %v", dk.name, entry.DecidedByMe, dk.wantMine)
		}
		wantDecided := 0
		if dk.taken {
			wantDecided = 1
		}
		if entry.DeckBlocksTotal != 1 || entry.DeckBlocksDecided != wantDecided {
			t.Errorf("%s: counts = %d/%d, want %d/1", dk.name, entry.DeckBlocksDecided, entry.DeckBlocksTotal, wantDecided)
		}
	}
}
