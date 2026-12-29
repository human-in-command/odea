package postgres_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestDocumentsEncryptionMigration000120(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000120_")); err != nil {
		t.Fatalf("migrate pre-000120: %v", err)
	}

	var userID, machineID, agentID, threadID, deckID, docID, blockID, proposalID, remarkID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('docmig', 'Doc Mig', 'docmig@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'migbox', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'docmig', 'odea', $2) RETURNING id`, machineID, userID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Documents migration', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&deckID, `
		INSERT INTO decks (thread_id, title, owner_agent, nature, choice, state, round, question)
		VALUES ($1, 'Legacy Deck', $2, 'decide', '[{"key":"kept","label":"Keep"},{"key":"discarded","label":"Drop"}]'::jsonb, 'reviewed', 1, 'Legacy question')
		RETURNING id
	`, threadID, agentID)
	seed(&docID, `
		INSERT INTO documents (thread_id, deck_id, title, content, created_by)
		VALUES ($1, $2, 'Legacy Doc', 'Legacy document body', $3)
		RETURNING id
	`, threadID, deckID, agentID)
	seed(&blockID, `
		INSERT INTO blocks (deck_id, thread_id, position, round, type, content, version, created_by, owner_agent, updated_by, choices)
		VALUES ($1, $2, 1, 1, 'text', 'Legacy block body', 1, $3, $3, $3, '[{"key":"kept","label":"Keep"},{"key":"discarded","label":"Drop"}]'::jsonb)
		RETURNING id
	`, deckID, threadID, agentID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, round, operation, content, position, archived, by_agent)
		VALUES ($1, 1, 1, 'add', 'Legacy block body', 1, FALSE, $2)
	`, blockID, agentID); err != nil {
		t.Fatalf("seed block_versions: %v", err)
	}
	seed(&proposalID, `
		INSERT INTO block_proposals (block_id, deck_id, thread_id, operation, content, reason, version_base, state, by_agent)
		VALUES ($1, $2, $3, 'edit', 'Proposed body', 'Fix typo', 1, 'open', $4)
		RETURNING id
	`, blockID, deckID, threadID, agentID)
	seed(&remarkID, `
		INSERT INTO block_remarks (block_id, deck_id, thread_id, round, body, by_agent, anchor)
		VALUES ($1, $2, $3, 1, 'Legacy remark', $4, '{"quote":"Legacy"}'::jsonb)
		RETURNING id
	`, blockID, deckID, threadID, agentID)
	if _, err := pool.Exec(ctx, `UPDATE decks SET round = 2, state = 'draft' WHERE id = $1`, deckID); err != nil {
		t.Fatalf("advance deck round to seed deck_rounds: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000120: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000120_documents_encryption.sql")
	if err != nil {
		t.Fatalf("read 000120: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000120: %v", err)
	}

	for _, check := range []struct {
		name  string
		query string
		arg   any
	}{
		{"documents", `SELECT content_key_id FROM documents WHERE id = $1`, docID},
		{"decks", `SELECT content_key_id FROM decks WHERE id = $1`, deckID},
		{"blocks", `SELECT content_key_id FROM blocks WHERE id = $1`, blockID},
		{"block_versions", `SELECT content_key_id FROM block_versions WHERE block_id = $1 AND version = 1`, blockID},
		{"block_proposals", `SELECT content_key_id FROM block_proposals WHERE id = $1`, proposalID},
		{"block_remarks", `SELECT content_key_id FROM block_remarks WHERE id = $1`, remarkID},
		{"deck_rounds", `SELECT content_key_id FROM deck_rounds WHERE deck_id = $1 AND round = 1`, deckID},
	} {
		var keyID *string
		if err := pool.QueryRow(ctx, check.query, check.arg).Scan(&keyID); err != nil {
			t.Fatalf("read legacy %s content_key_id: %v", check.name, err)
		}
		if keyID != nil {
			t.Fatalf("legacy %s content_key_id = %q, want nil", check.name, *keyID)
		}
	}

	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("c3", 32))
	if err != nil {
		t.Fatalf("ring: %v", err)
	}
	rawChoices, _ := json.Marshal([]domain.DeckChoice{{Key: "kept", Label: "Keep"}, {Key: "discarded", Label: "Drop"}})
	sealedDeckChoice, dkKey, err := domain.WriteStoredContentJSON(domain.ContentEncryptionOn, ring, domain.ThreadContentScope("decks", "choice", threadID), rawChoices)
	if err != nil {
		t.Fatalf("seal deck choice: %v", err)
	}
	sealedDeckTitle, _, err := domain.WriteStoredContent(domain.ContentEncryptionOn, ring, domain.ThreadContentScope("decks", "title", threadID), "Encrypted Deck")
	if err != nil {
		t.Fatalf("seal deck title: %v", err)
	}
	var encDeckID int64
	seed(&encDeckID, `
		INSERT INTO decks (thread_id, title, owner_agent, nature, choice, content_key_id)
		VALUES ($1, $2, $3, 'decide', $4::jsonb, $5)
		RETURNING id
	`, threadID, sealedDeckTitle, agentID, sealedDeckChoice, dkKey)

	sealedBlockChoices, bkKey, err := domain.WriteStoredContentJSON(domain.ContentEncryptionOn, ring, domain.ThreadContentScope("blocks", "choices", threadID), rawChoices)
	if err != nil {
		t.Fatalf("seal block choices: %v", err)
	}
	sealedBlockContent, _, err := domain.WriteStoredContent(domain.ContentEncryptionOn, ring, domain.ThreadContentScope("blocks", "content", threadID), "Encrypted block")
	if err != nil {
		t.Fatalf("seal block content: %v", err)
	}
	var encBlockID int64
	seed(&encBlockID, `
		INSERT INTO blocks (deck_id, thread_id, position, round, type, content, version, created_by, owner_agent, updated_by, choices, content_key_id)
		VALUES ($1, $2, 1, 1, 'text', $3, 1, $4, $4, $4, $5::jsonb, $6)
		RETURNING id
	`, encDeckID, threadID, sealedBlockContent, agentID, sealedBlockChoices, bkKey)

	if _, err := pool.Exec(ctx, `
		INSERT INTO documents (thread_id, title, content, created_by, content_key_id)
		VALUES ($1, 'Bad Key', 'Body', $2, '   ')
	`, threadID, agentID); err == nil {
		t.Fatal("expected blank documents.content_key_id to fail CHECK")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO decks (thread_id, title, owner_agent, nature, choice, content_key_id)
		VALUES ($1, 'Bad Plain String Choice', $2, 'decide', '"not-an-array"'::jsonb, NULL)
	`, threadID, agentID); err == nil {
		t.Fatal("expected string decks.choice with NULL content_key_id to fail CHECK")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO blocks (deck_id, thread_id, position, round, type, content, version, created_by, owner_agent, updated_by, choices, content_key_id)
		VALUES ($1, $2, 2, 1, 'text', 'Plain block', 1, $3, $3, $3, '"not-an-array"'::jsonb, NULL)
	`, deckID, threadID, agentID); err == nil {
		t.Fatal("expected string blocks.choices with NULL content_key_id to fail CHECK")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO block_versions (block_id, version, round, operation, content, position, archived, by_agent, content_key_id)
		VALUES ($1, 9, 1, 'edit', 'x', 1, FALSE, $2, '')
	`, encBlockID, agentID); err == nil {
		t.Fatal("expected empty block_versions.content_key_id to fail CHECK")
	}
}
