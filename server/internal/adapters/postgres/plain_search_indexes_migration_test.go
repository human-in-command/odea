package postgres_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	memoryports "odea/server/internal/ports/memory"
	"odea/server/internal/testpg"
)

type plainIndexSeed struct {
	userID        int64
	agentID       int64
	plainThreadID int64
	encThreadID   int64
	plainMsgID    int64
	encMsgID      int64
	plainDeckID   int64
	encDeckID     int64
	plainBlockID  int64
	encBlockID    int64
	plainCardID   int64
	encCardID     int64
}

func TestPlainSearchIndexesMigrationSQL(t *testing.T) {
	t.Parallel()
	raw, err := fs.ReadFile(migrations.FS, "000134_plain_search_indexes.sql")
	if err != nil {
		t.Fatalf("read 000134: %v", err)
	}
	sqlText := string(raw)
	if strings.Contains(strings.ToUpper(sqlText), "CONCURRENTLY") {
		t.Fatal("000134 must stay single-transaction safe")
	}

	created := []string{
		"ix_messages_search_vector_plain",
		"ix_threads_search_vector_plain",
		"ix_blocks_search_vector_plain",
		"ix_messages_answered_card_search_plain",
	}
	dropped := []string{
		"ix_messages_search_vector",
		"ix_threads_search_vector",
		"ix_blocks_search_vector",
		"ix_messages_answered_card_search",
	}
	lastCreate := -1
	for _, name := range created {
		pos := strings.Index(sqlText, "CREATE INDEX IF NOT EXISTS "+name)
		if pos < 0 {
			t.Fatalf("000134 must create %s", name)
		}
		if pos > lastCreate {
			lastCreate = pos
		}
	}
	firstDrop := len(sqlText)
	for _, name := range dropped {
		pos := strings.Index(sqlText, "DROP INDEX IF EXISTS "+name+";")
		if pos < 0 {
			t.Fatalf("000134 must drop %s", name)
		}
		if pos < lastCreate {
			t.Fatalf("000134 must create partial indexes before dropping %s", name)
		}
		if pos < firstDrop {
			firstDrop = pos
		}
	}
	for _, table := range []string{"messages", "threads", "blocks"} {
		pos := strings.Index(sqlText, "ANALYZE "+table+";")
		if pos < 0 {
			t.Fatalf("000134 must analyze %s", table)
		}
		if pos < lastCreate || pos > firstDrop {
			t.Fatalf("000134 must run ANALYZE %s after CREATE INDEX and before DROP INDEX", table)
		}
	}
	if strings.Contains(strings.ToUpper(sqlText[firstDrop:]), "ANALYZE") {
		t.Fatal("000134 must not run ANALYZE after the first DROP INDEX")
	}

	flat := func(input string) string {
		return strings.Join(strings.Fields(strings.ReplaceAll(input, "m.", "")), " ")
	}
	flatMigration := flat(sqlText)
	query, _ := postgres.MemoryDecisionsQuery(memoryports.DecisionFilter{
		ViewerUserID: 1,
		ThreadID:     7,
		Limit:        5,
		Terms:        []domain.MemorySearchTerm{{Words: []string{"alphaopt"}}},
	})
	flatQuery := flat(query)
	for _, part := range []string{
		"to_tsvector('agora_search', answered_card_search_text(content, answer_text, options, answer_options))",
		"kind = 'request' AND answered_at IS NOT NULL AND withdrawn_at IS NULL",
		"deleted_at IS NULL AND archived_at IS NULL",
		"content_key_id IS NULL",
	} {
		if !strings.Contains(flatMigration, part) || !strings.Contains(flatQuery, part) {
			t.Errorf("000134 and MemoryDecisionsQuery must both contain %q", part)
		}
	}
}

func TestPlainSearchIndexesMigration000134(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000134_")); err != nil {
		t.Fatalf("migrate pre-000134: %v", err)
	}

	ring := mustRing(t, "v1", 0x33, nil)
	seed := seedPlainSearchIndexesFixture(ctx, t, pool, ring)
	assertIndexPresence(ctx, t, pool, []string{
		"ix_messages_search_vector",
		"ix_threads_search_vector",
		"ix_blocks_search_vector",
		"ix_messages_answered_card_search",
	}, true)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000134: %v", err)
	}
	rerunPlainSearchIndexesMigration(ctx, t, pool)

	assertIndexPresence(ctx, t, pool, []string{
		"ix_messages_search_vector",
		"ix_threads_search_vector",
		"ix_blocks_search_vector",
		"ix_messages_answered_card_search",
	}, false)
	assertPartialPlainIndexes(ctx, t, pool)
	assertPartialGINPlans(ctx, t, pool, seed, "alpha", "alphaopt")

	scope := memoryports.SearchScope{
		ThreadIDs: []int64{seed.plainThreadID, seed.encThreadID},
		AgentID:   seed.agentID,
	}
	assertMixedAndPlainSearchBeforeDecrypt(ctx, t, pool, ring, seed, scope)

	decryptFixtureBackToPlain(ctx, t, pool, ring, seed)

	assertPlainSearchAfterDecrypt(ctx, t, pool, seed, scope)
	assertPartialGINPlans(ctx, t, pool, seed, "beta", "betaopt")
}

func seedPlainSearchIndexesFixture(ctx context.Context, t *testing.T, pool *pgxpool.Pool, ring domain.SecretKeyRing) plainIndexSeed {
	t.Helper()
	now := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	var seed plainIndexSeed

	seed.userID = pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state, created_at)
		VALUES ('plain_idx_mig', 'Plain Index Mig', 'plain-idx-mig@example.test', 'active', $1)
		RETURNING id
	`, now)
	machineID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'plain-idx-box', 'machine', $2)
		RETURNING id
	`, seed.userID, now)
	seed.agentID = pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, agent_type, name, repo)
		VALUES ($1, 'agent', 'plain-idx-worker', 'demo/repo')
		RETURNING id
	`, machineID)

	ownerScope := domain.OwnerSearchMarkScope(seed.userID)
	seed.plainThreadID = pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, goal, created_by, scope, owner_user_id, last_activity_at)
		VALUES ('Plain alpha thread', 'Plain alpha goal', $1, 'personal', $2, $3)
		RETURNING id
	`, seed.agentID, seed.userID, now)
	seed.encThreadID = pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id, last_activity_at)
		VALUES ('placeholder', $1, 'personal', $2, $3)
		RETURNING id
	`, seed.agentID, seed.userID, now.Add(time.Minute))

	sealedSubj := mustSealText(t, ring, domain.ThreadContentScope("threads", "subject", seed.encThreadID), "Encrypted beta thread")
	sealedGoal := mustSealText(t, ring, domain.ThreadContentScope("threads", "goal", seed.encThreadID), "Encrypted beta goal")
	threadMarks := mustMarks(t, ring, ownerScope, "Encrypted beta thread", "Encrypted beta goal")
	if _, err := pool.Exec(ctx, `
		UPDATE threads SET subject = $2, goal = $3, content_key_id = $4, search_marks = $5
		WHERE id = $1
	`, seed.encThreadID, sealedSubj.Value, sealedGoal.Value, sealedSubj.KeyID, threadMarks); err != nil {
		t.Fatalf("seal thread: %v", err)
	}

	for _, tid := range []int64{seed.plainThreadID, seed.encThreadID} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, role)
			VALUES ($1, $2, 'member')
		`, tid, seed.agentID); err != nil {
			t.Fatalf("add participant %d: %v", tid, err)
		}
	}

	seedMessagesAndCards(ctx, t, pool, ring, ownerScope, now, &seed)
	seedDecksAndBlocks(ctx, t, pool, ring, ownerScope, now, &seed)
	return seed
}

func seedMessagesAndCards(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	ring domain.SecretKeyRing,
	ownerScope domain.SearchMarkScope,
	now time.Time,
	seed *plainIndexSeed,
) {
	t.Helper()
	seed.plainMsgID = pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, 'plain alpha message body', $4)
		RETURNING id
	`, seed.plainThreadID, seed.userID, seed.agentID, now.Add(2*time.Minute))

	sealedMsg := mustSealText(t, ring, domain.ThreadContentScope("messages", "content", seed.encThreadID), "encrypted beta message body")
	msgMarks := mustMarks(t, ring, ownerScope, "encrypted beta message body")
	seed.encMsgID = pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, content_key_id, search_marks, created_at)
		VALUES ($1, $2, 'message', $3, $4, $5, $6, $7)
		RETURNING id
	`, seed.encThreadID, seed.userID, seed.agentID, sealedMsg.Value, sealedMsg.KeyID, msgMarks, now.Add(3*time.Minute))

	seed.plainCardID = pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answer_text, answered_at, created_at)
		VALUES ($1, $2, 'request', $3, 'Plain card question?', '["alphaopt","otheropt"]'::jsonb, '[0]'::jsonb, 'plain alpha answer', $4, $4)
		RETURNING id
	`, seed.plainThreadID, seed.userID, seed.agentID, now.Add(4*time.Minute))

	sealedQuestion := mustSealText(t, ring, domain.ThreadContentScope("messages", "content", seed.encThreadID), "Encrypted card question?")
	sealedAnswer := mustSealText(t, ring, domain.ThreadContentScope("messages", "answer_text", seed.encThreadID), "encrypted beta answer")
	rawOpts, err := json.Marshal([]string{"betaopt", "otheropt"})
	if err != nil {
		t.Fatalf("marshal options: %v", err)
	}
	sealedOpts, err := domain.SealContentJSON(ring, domain.ThreadContentScope("messages", "options", seed.encThreadID), rawOpts)
	if err != nil {
		t.Fatalf("seal card options: %v", err)
	}
	cardMarks := mustMarks(t, ring, ownerScope, "Encrypted card question?", "encrypted beta answer", "betaopt", "otheropt")
	seed.encCardID = pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answer_text, answered_at, content_key_id, search_marks, created_at)
		VALUES ($1, $2, 'request', $3, $4, $5::jsonb, '[0]'::jsonb, $6, $7, $8, $9, $7)
		RETURNING id
	`, seed.encThreadID, seed.userID, seed.agentID, sealedQuestion.Value, sealedOpts.Value, sealedAnswer.Value, now.Add(5*time.Minute), sealedQuestion.KeyID, cardMarks)

	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answer_text, answered_at, created_at)
		SELECT $1::bigint, $2::bigint, 'request', $3::bigint, 'Filler question ' || seq,
		       '["filleropt","otheropt"]'::jsonb, '[0]'::jsonb, 'filler answer',
		       $4::timestamptz - seq * interval '1 second',
		       $4::timestamptz - seq * interval '1 second'
		FROM generate_series(1, 500) AS seq
	`, seed.plainThreadID, seed.userID, seed.agentID, now); err != nil {
		t.Fatalf("seed filler cards: %v", err)
	}
}

func seedDecksAndBlocks(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	ring domain.SecretKeyRing,
	ownerScope domain.SearchMarkScope,
	now time.Time,
	seed *plainIndexSeed,
) {
	t.Helper()
	seed.plainDeckID = pgSeedOne(t, ctx, pool, `
		INSERT INTO decks (thread_id, title, owner_agent, state, created_at)
		VALUES ($1, 'Plain deck', $2, 'ready', $3)
		RETURNING id
	`, seed.plainThreadID, seed.agentID, now.Add(6*time.Minute))
	if _, err := pool.Exec(ctx, `
		INSERT INTO deck_threads (deck_id, thread_id, is_origin)
		VALUES ($1, $2, TRUE)
	`, seed.plainDeckID, seed.plainThreadID); err != nil {
		t.Fatalf("link plain deck: %v", err)
	}
	seed.plainBlockID = pgSeedOne(t, ctx, pool, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by, updated_at)
		VALUES ($1, $2, 1, 'text', 'plain alpha block body', 1, $3, $3, $3, $4)
		RETURNING id
	`, seed.plainDeckID, seed.plainThreadID, seed.agentID, now.Add(6*time.Minute))

	sealedDeckTitle := mustSealText(t, ring, domain.ThreadContentScope("decks", "title", seed.encThreadID), "Encrypted deck")
	seed.encDeckID = pgSeedOne(t, ctx, pool, `
		INSERT INTO decks (thread_id, title, content_key_id, owner_agent, state, created_at)
		VALUES ($1, $2, $3, $4, 'ready', $5)
		RETURNING id
	`, seed.encThreadID, sealedDeckTitle.Value, sealedDeckTitle.KeyID, seed.agentID, now.Add(7*time.Minute))
	if _, err := pool.Exec(ctx, `
		INSERT INTO deck_threads (deck_id, thread_id, is_origin)
		VALUES ($1, $2, TRUE)
	`, seed.encDeckID, seed.encThreadID); err != nil {
		t.Fatalf("link encrypted deck: %v", err)
	}
	sealedBlock := mustSealText(t, ring, domain.ThreadContentScope("blocks", "content", seed.encThreadID), "encrypted beta block body")
	blockMarks := mustMarks(t, ring, ownerScope, "encrypted beta block body")
	seed.encBlockID = pgSeedOne(t, ctx, pool, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, content_key_id, search_marks, version, created_by, owner_agent, updated_by, updated_at)
		VALUES ($1, $2, 1, 'text', $3, $4, $5, 1, $6, $6, $6, $7)
		RETURNING id
	`, seed.encDeckID, seed.encThreadID, sealedBlock.Value, sealedBlock.KeyID, blockMarks, seed.agentID, now.Add(7*time.Minute))
}

func rerunPlainSearchIndexesMigration(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	body, err := fs.ReadFile(migrations.FS, "000134_plain_search_indexes.sql")
	if err != nil {
		t.Fatalf("read 000134: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000134 SQL: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000134_plain_search_indexes.sql'`); err != nil {
		t.Fatalf("forget 000134: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("re-apply 000134 via MigrateFromFS: %v", err)
	}
}

func assertIndexPresence(ctx context.Context, t *testing.T, pool *pgxpool.Pool, names []string, want bool) {
	t.Helper()
	for _, name := range names {
		var exists bool
		if err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = current_schema() AND indexname = $1
			)
		`, name).Scan(&exists); err != nil {
			t.Fatalf("check index %s: %v", name, err)
		}
		if exists != want {
			t.Fatalf("index %s exists = %v, want %v", name, exists, want)
		}
	}
}

func assertPartialPlainIndexes(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	wantIndexes := []struct {
		table string
		name  string
	}{
		{"messages", "ix_messages_search_vector_plain"},
		{"threads", "ix_threads_search_vector_plain"},
		{"blocks", "ix_blocks_search_vector_plain"},
		{"messages", "ix_messages_answered_card_search_plain"},
	}
	for _, spec := range wantIndexes {
		var indexDef string
		if err := pool.QueryRow(ctx, `
			SELECT indexdef FROM pg_indexes
			WHERE schemaname = current_schema() AND tablename = $1 AND indexname = $2
		`, spec.table, spec.name).Scan(&indexDef); err != nil {
			t.Fatalf("read indexdef for %s on %s: %v", spec.name, spec.table, err)
		}
		if !strings.Contains(indexDef, "content_key_id IS NULL") {
			t.Fatalf("index %s must filter content_key_id IS NULL, got:\n%s", spec.name, indexDef)
		}
	}
}

func explainBitmapPlan(ctx context.Context, t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin explain: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off; SET LOCAL enable_indexscan = off`); err != nil {
		t.Fatalf("set planner flags: %v", err)
	}
	rows, err := tx.Query(ctx, `EXPLAIN `+query, args...)
	if err != nil {
		t.Fatalf("explain %s: %v", query, err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan plan line: %v", err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate plan: %v", err)
	}
	return plan.String()
}

func assertPartialGINPlans(ctx context.Context, t *testing.T, pool *pgxpool.Pool, seed plainIndexSeed, word, cardWord string) {
	t.Helper()
	checks := []struct {
		indexName string
		query     string
		args      []any
	}{
		{
			indexName: "ix_messages_search_vector_plain",
			query:     `SELECT id FROM messages WHERE content_key_id IS NULL AND search_vector @@ to_tsquery('agora_search', $1)`,
			args:      []any{word},
		},
		{
			indexName: "ix_threads_search_vector_plain",
			query:     `SELECT id FROM threads WHERE content_key_id IS NULL AND search_vector @@ to_tsquery('agora_search', $1)`,
			args:      []any{word},
		},
		{
			indexName: "ix_blocks_search_vector_plain",
			query:     `SELECT id FROM blocks WHERE content_key_id IS NULL AND search_vector @@ to_tsquery('agora_search', $1)`,
			args:      []any{word},
		},
	}
	for _, check := range checks {
		plan := explainBitmapPlan(ctx, t, pool, check.query, check.args...)
		if !strings.Contains(plan, check.indexName) {
			t.Fatalf("expected %s in plan for %q:\n%s", check.indexName, word, plan)
		}
	}

	cardQuery, cardArgs := postgres.MemoryDecisionsQuery(memoryports.DecisionFilter{
		ViewerUserID:  seed.userID,
		ViewerAgentID: seed.agentID,
		Terms:         []domain.MemorySearchTerm{{Words: []string{cardWord}}},
		Limit:         20,
	})
	cardPlan := explainBitmapPlan(ctx, t, pool, cardQuery, cardArgs...)
	if !strings.Contains(cardPlan, "ix_messages_answered_card_search_plain") {
		t.Fatalf("expected ix_messages_answered_card_search_plain in plan for %q:\n%s", cardWord, cardPlan)
	}
}

func assertMixedAndPlainSearchBeforeDecrypt(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	ring domain.SecretKeyRing,
	seed plainIndexSeed,
	scope memoryports.SearchScope,
) {
	t.Helper()
	mixedSearch := postgres.NewMemorySearchRepo(pool, ring)
	plainSearch := postgres.NewMemorySearchRepo(pool, domain.SecretKeyRing{})

	assertMatchIDs(ctx, t, plainSearch, scope, "alpha", "threads", []int64{seed.plainThreadID})
	assertMatchIDs(ctx, t, plainSearch, scope, "alpha", "messages", []int64{seed.plainMsgID})
	assertMatchIDs(ctx, t, plainSearch, scope, "alpha", "documents", []int64{seed.plainDeckID})
	assertMatchIDs(ctx, t, plainSearch, scope, "beta", "threads", nil)
	assertMatchIDs(ctx, t, plainSearch, scope, "beta", "messages", nil)
	assertMatchIDs(ctx, t, plainSearch, scope, "beta", "documents", nil)

	assertMatchIDs(ctx, t, mixedSearch, scope, "beta", "threads", []int64{seed.encThreadID})
	assertMatchIDs(ctx, t, mixedSearch, scope, "beta", "messages", []int64{seed.encMsgID})
	assertMatchIDs(ctx, t, mixedSearch, scope, "beta", "documents", []int64{seed.encDeckID})

	plainDecisions := postgres.NewMemoryDecisionsRepo(pool, domain.SecretKeyRing{})
	mixedDecisions := postgres.NewMemoryDecisionsRepo(pool, ring)
	assertCardIDs(ctx, t, plainDecisions, seed, "alphaopt", []int64{seed.plainCardID})
	assertCardIDs(ctx, t, plainDecisions, seed, "betaopt", nil)
	assertCardIDs(ctx, t, mixedDecisions, seed, "betaopt", []int64{seed.encCardID})
}

func decryptFixtureBackToPlain(ctx context.Context, t *testing.T, pool *pgxpool.Pool, ring domain.SecretKeyRing, seed plainIndexSeed) {
	t.Helper()
	contentRepo := postgres.NewContentRepo(pool)
	for _, table := range []string{"threads", "messages", "decks", "blocks"} {
		result, err := contentRepo.ReencryptTableBatch(
			ctx, table, domain.ContentReencryptTargetPlain, ring, contentports.ContentBatchCursor{}, 100, false,
		)
		if err != nil {
			t.Fatalf("decrypt %s back to plain: %v", table, err)
		}
		if result.Decrypted == 0 || result.Unreadable != 0 {
			t.Fatalf("decrypt %s result = %+v, want Decrypted > 0 and Unreadable == 0", table, result)
		}
	}

	for table, rowID := range map[string]int64{
		"threads":  seed.encThreadID,
		"messages": seed.encMsgID,
		"blocks":   seed.encBlockID,
	} {
		var keyID *string
		var marks []int64
		if err := pool.QueryRow(ctx, `SELECT content_key_id, search_marks FROM `+table+` WHERE id = $1`, rowID).Scan(&keyID, &marks); err != nil {
			t.Fatalf("verify plain %s %d: %v", table, rowID, err)
		}
		if keyID != nil || marks != nil {
			t.Fatalf("decrypted %s %d must be plain, got keyID=%v marks=%v", table, rowID, keyID, marks)
		}
	}

	if _, err := pool.Exec(ctx, `ANALYZE messages; ANALYZE threads; ANALYZE blocks;`); err != nil {
		t.Fatalf("analyze after decrypt: %v", err)
	}
}

func assertPlainSearchAfterDecrypt(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	seed plainIndexSeed,
	scope memoryports.SearchScope,
) {
	t.Helper()
	plainSearch := postgres.NewMemorySearchRepo(pool, domain.SecretKeyRing{})
	assertMatchIDs(ctx, t, plainSearch, scope, "beta", "threads", []int64{seed.encThreadID})
	assertMatchIDs(ctx, t, plainSearch, scope, "beta", "messages", []int64{seed.encMsgID})
	assertMatchIDs(ctx, t, plainSearch, scope, "beta", "documents", []int64{seed.encDeckID})

	plainDecisions := postgres.NewMemoryDecisionsRepo(pool, domain.SecretKeyRing{})
	assertCardIDs(ctx, t, plainDecisions, seed, "betaopt", []int64{seed.encCardID})
}

func assertMatchIDs(
	ctx context.Context,
	t *testing.T,
	repo *postgres.MemorySearchRepo,
	scope memoryports.SearchScope,
	word string,
	searchScope string,
	want []int64,
) {
	t.Helper()
	matches, err := repo.FindMatches(ctx, scope, mustQuery(t, domain.MemorySearchInput{
		Text:  word,
		Scope: searchScope,
		Limit: 20,
	}))
	if err != nil {
		t.Fatalf("FindMatches(%q, %q): %v", word, searchScope, err)
	}
	var got []int64
	for _, match := range matches {
		got = append(got, match.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("FindMatches(%q, %q) = %v, want %v", word, searchScope, got, want)
	}
}

func assertCardIDs(
	ctx context.Context,
	t *testing.T,
	repo *postgres.MemoryDecisionsRepo,
	seed plainIndexSeed,
	word string,
	want []int64,
) {
	t.Helper()
	records, err := repo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID:  seed.userID,
		ViewerAgentID: seed.agentID,
		Terms:         mustQuery(t, domain.MemorySearchInput{Text: word}).Terms,
		Limit:         20,
	})
	if err != nil {
		t.Fatalf("ListDecisionRecords(%q): %v", word, err)
	}
	var got []int64
	for _, record := range records {
		if record.Card != nil {
			got = append(got, record.Card.MessageID)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("ListDecisionRecords(%q) = %v, want %v", word, got, want)
	}
}
