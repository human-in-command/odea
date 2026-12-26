package postgres_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

// searchedCardTextBefore000086 is the text the decision search computed at
// query time, word for word: the reference of "same results".
const searchedCardTextBefore000086 = `concat_ws(' ', m.content, m.answer_text, (
	SELECT string_agg(m.options ->> o.idx::int, ' ')
	FROM jsonb_array_elements_text(
		CASE WHEN jsonb_typeof(m.answer_options) = 'array' THEN m.answer_options ELSE '[]'::jsonb END
	) AS o(idx)))`

// TestAnsweredCardSearchIndexMigration000086 adds the index to a populated
// database, then checks that the decision search finds the same cards as before,
// reading them from the index.
func TestAnsweredCardSearchIndexMigration000086(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000086_")); err != nil {
		t.Fatalf("migrate pre-000086: %v", err)
	}
	userID, agentID, threadID := seedAnsweredCards(ctx, t, pool)

	words := []string{"needle", "postgres", "sqlite", "écrit", "ecrit", "question", "absent"}
	before := map[string][]int64{}
	for _, word := range words {
		before[word] = queryIDs(ctx, t, pool, `
			SELECT m.id FROM messages m
			WHERE m.kind = 'request' AND m.answered_at IS NOT NULL AND m.withdrawn_at IS NULL
			  AND m.deleted_at IS NULL AND m.archived_at IS NULL
			  AND to_tsvector('agora_search', `+searchedCardTextBefore000086+`) @@ to_tsquery('agora_search', $1)
			ORDER BY date_trunc('milliseconds', m.answered_at) DESC, m.id DESC`, word)
	}
	if len(before["needle"]) != 1 || len(before["postgres"]) == 0 || len(before["sqlite"]) == 0 {
		t.Fatalf("the fixture must yield matches: %v", before)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000086: %v", err)
	}
	// Idempotent rerun: forget the applied version so the migrator runs it again.
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000086_answered_card_search.sql'`); err != nil {
		t.Fatalf("forget migration 000086: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("rerun 000086: %v", err)
	}

	differing := queryIDs(ctx, t, pool, `
		SELECT m.id FROM messages m
		WHERE answered_card_search_text(m.content, m.answer_text, m.options, m.answer_options)
		      IS DISTINCT FROM `+searchedCardTextBefore000086)
	if len(differing) != 0 {
		t.Fatalf("the searched text changed for messages %v", differing)
	}

	repo := postgres.NewMemoryDecisionsRepo(pool, domain.SecretKeyRing{})
	filter := memoryports.DecisionFilter{ViewerUserID: userID, ViewerAgentID: agentID, Limit: 10000}
	for _, word := range words {
		filter.Terms = []domain.MemorySearchTerm{{Words: []string{word}}}
		records, err := repo.ListDecisionRecords(ctx, filter)
		if err != nil {
			t.Fatalf("search %q: %v", word, err)
		}
		var got []int64
		for _, r := range records {
			if r.Card != nil {
				got = append(got, r.Card.MessageID)
			}
		}
		if !reflect.DeepEqual(before[word], got) {
			t.Errorf("search %q: cards %v before, %v after", word, before[word], got)
		}
	}

	// Stored rows the previous expression could not read do not fail a write.
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answered_at)
		VALUES ($1, $2, 'request', $3, 'Unreadable', '["a"]', '["x", 1.5, 99999999999, null, 7]', now())`,
		threadID, userID, agentID); err != nil {
		t.Fatalf("insert an unreadable choice: %v", err)
	}
	filter.Terms = []domain.MemorySearchTerm{{Words: []string{"unreadable"}}}
	if records, err := repo.ListDecisionRecords(ctx, filter); err != nil || len(records) != 1 ||
		records[0].Card == nil || !reflect.DeepEqual(records[0].Card.AnswerOptions, []int{7}) {
		t.Fatalf("read an unreadable choice: %+v, err %v", records, err)
	}

	filter.Terms = []domain.MemorySearchTerm{{Words: []string{"needle"}}}
	query, args := postgres.MemoryDecisionsQuery(filter)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Leaves bitmap scans, the only way to read a GIN index.
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off; SET LOCAL enable_indexscan = off`); err != nil {
		t.Fatalf("set: %v", err)
	}
	rows, err := tx.Query(ctx, `EXPLAIN `+query, args...)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read plan: %v", err)
	}
	if !strings.Contains(plan.String(), "ix_messages_answered_card_search") {
		t.Fatalf("the search must read cards from their index:\n%s", plan.String())
	}
}

// seedAnsweredCards fills one thread with many answered cards of every shape of
// answer, and cards the search must not see. One card alone holds "needle".
func seedAnsweredCards(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (userID, agentID, threadID int64) {
	t.Helper()
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}
	userID = insert(`INSERT INTO users (login, display_name, email, platform_admin) VALUES ('operator', 'Operator', 'operator@example.test', TRUE) RETURNING id`)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID = insert(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'worker', 'agent', 'repo') RETURNING id`, machineID)
	threadID = insert(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Cards', $1, $2, 'personal') RETURNING id`, userID, agentID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options,
		                      answer_options, answer_text, answered_at, withdrawn_at, archived_at)
		SELECT $1::bigint, $2::bigint, 'request', $3::bigint, 'Question ' || n,
		       CASE WHEN n % 6 = 0 THEN NULL ELSE '["postgres","sqlite"]'::jsonb END,
		       CASE n % 6 WHEN 0 THEN NULL WHEN 1 THEN '[0]' WHEN 2 THEN '[1,0]' WHEN 3 THEN '[-1]'
		                  WHEN 4 THEN '[9]' ELSE '{}' END::jsonb,
		       CASE WHEN n = 1000 THEN 'needle' WHEN n % 4 = 0 THEN 'écrit' END,
		       now() - n * interval '1 second',
		       CASE WHEN n % 17 = 0 THEN now() END,
		       CASE WHEN n % 19 = 0 THEN now() END
		FROM generate_series(1, 3000) AS n`, threadID, userID, agentID); err != nil {
		t.Fatalf("seed cards: %v", err)
	}
	return userID, agentID, threadID
}

func queryIDs(ctx context.Context, t *testing.T, pool *pgxpool.Pool, query string, args ...any) []int64 {
	t.Helper()
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read: %v", err)
	}
	return ids
}
