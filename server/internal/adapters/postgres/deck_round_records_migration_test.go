package postgres_test

import (
	"context"
	"io/fs"
	"reflect"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func TestDeckRoundRecordsMigration000092(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000092_")); err != nil {
		t.Fatalf("migrate pre-000092: %v", err)
	}
	var userID, machineID, agentID, humanID, threadID, olderID, olderBlock, sentID, sentBlock int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&humanID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'human', 'owner', '') RETURNING id`, machineID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&olderID, `INSERT INTO decks (thread_id, title, owner_agent, nature, round) VALUES ($1, 'Older', $2, 'read', 3) RETURNING id`, threadID, agentID)
	seed(&olderBlock, `INSERT INTO blocks (deck_id, thread_id, position, round, type, content, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 1, 1, 'text', 'Third', 3, $3, $3, $3, now(), now()) RETURNING id`, olderID, threadID, agentID)
	for round, body := range []string{"First", "Second", "Third"} {
		exec(`INSERT INTO block_versions (block_id, version, round, operation, content, position, archived, by_agent)
			VALUES ($1, $2, $2, 'edit', $3, 1, FALSE, $4)`, olderBlock, round+1, body, agentID)
	}
	seed(&sentID, `INSERT INTO decks (thread_id, title, owner_agent, nature, state) VALUES ($1, 'Sent before', $2, 'read', 'reviewed') RETURNING id`, threadID, agentID)
	seed(&sentBlock, `INSERT INTO blocks (deck_id, thread_id, position, round, type, content, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 1, 1, 'text', 'Answered', 1, $3, $3, $3, now(), now()) RETURNING id`, sentID, threadID, agentID)
	exec(`INSERT INTO block_versions (block_id, version, round, operation, content, position, archived, by_agent)
		VALUES ($1, 1, 1, 'add', 'Answered', 1, FALSE, $2)`, sentBlock, agentID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000092: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000092_deck_round_records.sql")
	if err != nil {
		t.Fatalf("read 000092: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000092: %v", err)
	}

	repo := postgres.NewContentRepo(pool)
	read := func(deckID int64, round int) domain.Deck {
		t.Helper()
		dk, _, err := repo.GetDeckForRound(ctx, threadID, deckID, false, round)
		if err != nil {
			t.Fatalf("read round %d: %v", round, err)
		}
		return dk
	}
	older := read(olderID, 1)
	if len(older.Blocks) != 1 || *older.Blocks[0].Content != "First" || older.Title != "Older" {
		t.Fatalf("a round closed before the upgrade reads as before: %+v", older.Blocks)
	}
	if opened, err := repo.OpenNextRoundIfReviewed(ctx, sentID); err != nil || !opened {
		t.Fatalf("open the round after one answered before the upgrade: %v, %v", opened, err)
	}
	exec(`UPDATE blocks SET archived_at = now(), archived_by = $2 WHERE id = $1`, sentBlock, agentID)
	exec(`UPDATE decks SET title = 'Renamed' WHERE id = $1`, sentID)
	if sent := read(sentID, 1); sent.Title != "Sent before" || len(sent.Blocks) != 1 {
		t.Fatalf("a round answered before the upgrade is recorded when the next one opens: %q, %d panels", sent.Title, len(sent.Blocks))
	}

	question := "Which colour?"
	recommended := 2
	choices := []domain.DeckChoice{{Key: "blue", Label: "Blue"}, {Key: "green", Label: "Green"}}
	deck, err := repo.CreateDeck(ctx, domain.Deck{
		ThreadID: threadID, Title: "Colours", OwnerAgent: agentID, Nature: "decide", Question: &question,
	}, false, "", time.Now())
	if err != nil {
		t.Fatalf("create deck: %v", err)
	}
	add := func(content string) domain.Block {
		t.Helper()
		b, err := repo.CreateBlock(ctx, domain.Block{
			DeckID: deck.ID, ThreadID: threadID, Type: "text", Content: &content,
			Choices: choices, Recommended: &recommended, CreatedBy: agentID, OwnerAgent: agentID,
		}, time.Now())
		if err != nil {
			t.Fatalf("add block: %v", err)
		}
		return b
	}
	first, second := add("One"), add("Two")
	green := "green"
	if _, err := repo.UpdateBlockStatus(ctx, threadID, second.ID, &green, 0, humanID, nil, time.Now()); err != nil {
		t.Fatalf("answer: %v", err)
	}
	if err := repo.SetDeckStateOnFeedbackSend(ctx, deck.ID, "reviewed", time.Now()); err != nil {
		t.Fatalf("send: %v", err)
	}
	type panel struct {
		ID          int64
		Version     int
		Position    int
		Content     string
		Status      string
		Recommended int
		Beside      bool
		Choices     []domain.DeckChoice
	}
	view := func(dk domain.Deck) []panel {
		out := []panel{}
		for _, b := range dk.Blocks {
			p := panel{ID: b.ID, Version: b.Version, Position: b.Position, Content: *b.Content, Choices: b.Choices}
			if b.Status != nil {
				p.Status = *b.Status
			}
			if b.Recommended != nil {
				p.Recommended = *b.Recommended
			}
			p.Beside = b.Beside != nil && *b.Beside
			out = append(out, p)
		}
		return out
	}
	blue := "blue"
	if _, err := repo.UpdateBlockStatus(ctx, threadID, second.ID, &blue, 0, humanID, nil, time.Now()); err != nil {
		t.Fatalf("change the answer: %v", err)
	}
	want := view(read(deck.ID, 1))

	exec(`UPDATE blocks SET archived_at = now(), archived_by = $2 WHERE id = $1`, second.ID, agentID)
	exec(`UPDATE decks SET state = 'ready' WHERE id = $1`, deck.ID)
	if err := repo.SetDeckStateOnFeedbackSend(ctx, deck.ID, "reviewed", time.Now()); err != nil {
		t.Fatalf("send again: %v", err)
	}

	if err := repo.AdvanceDeckRoundOnBlockEdit(ctx, deck.ID, 2); err != nil {
		t.Fatalf("advance: %v", err)
	}
	red := []byte(`[{"key":"red","label":"Red"},{"key":"yellow","label":"Yellow"}]`)
	text := "One again"
	update := contentports.BlockEditUpdate{
		BlockID: first.ID, Content: &text, Version: 2, AgentID: agentID, At: time.Now(), ChoicesRaw: red,
	}
	if err := repo.UpdateBlockEdit(ctx, update); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if err := repo.InsertBlockEditVersion(ctx, update, 2, 1, false); err != nil {
		t.Fatalf("edit version: %v", err)
	}
	exec(`UPDATE blocks SET position = position + 1, beside = TRUE WHERE deck_id = $1`, deck.ID)
	exec(`UPDATE decks SET title = 'Shapes', question = 'Which shape?' WHERE id = $1`, deck.ID)

	past := read(deck.ID, 1)
	if got := view(past); !reflect.DeepEqual(got, want) {
		t.Fatalf("the answered round moved:\n got %+v\nwant %+v", got, want)
	}
	if past.Title != "Colours" || past.Question == nil || *past.Question != question {
		t.Fatalf("title and question of the answered round: %q, %v", past.Title, past.Question)
	}
	if now := read(deck.ID, 2); now.Title != "Shapes" || len(now.Blocks) != 1 {
		t.Fatalf("the next round: %q, %d panels", now.Title, len(now.Blocks))
	}

	exec(`DELETE FROM block_versions WHERE block_id IN (SELECT id FROM blocks WHERE deck_id = $1)`, deck.ID)
	exec(`DELETE FROM blocks WHERE deck_id = $1`, deck.ID)
	exec(`DELETE FROM decks WHERE id = $1`, deck.ID)
}
