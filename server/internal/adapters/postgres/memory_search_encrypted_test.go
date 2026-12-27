package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/server/internal/testpg"
)

func mustRing(t *testing.T, activeID string, activeByte byte, former map[string]byte) domain.SecretKeyRing {
	t.Helper()
	ring, err := domain.NewSecretKeyRing(activeID, bytes.Repeat([]byte{activeByte}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("NewSecretKeyRing: %v", err)
	}
	for id, b := range former {
		if err := ring.AddKey(id, bytes.Repeat([]byte{b}, domain.SecretKeySizeBytes), false); err != nil {
			t.Fatalf("AddKey %s: %v", id, err)
		}
	}
	return ring
}

func mustSealText(t *testing.T, ring domain.SecretKeyRing, scope domain.ContentScope, plain string) domain.SealedContent {
	t.Helper()
	sealed, err := domain.SealContent(ring, scope, plain)
	if err != nil {
		t.Fatalf("SealContent(%+v): %v", scope, err)
	}
	return sealed
}

func mustMarks(t *testing.T, ring domain.SecretKeyRing, scope domain.SearchMarkScope, texts ...string) []int64 {
	t.Helper()
	marks, err := domain.SearchMarks(ring, scope, texts...)
	if err != nil {
		t.Fatalf("SearchMarks: %v", err)
	}
	return marks
}

func mustQuery(t *testing.T, in domain.MemorySearchInput) domain.MemorySearchQuery {
	t.Helper()
	q, ref := domain.BuildMemorySearchQuery(in)
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery(%+v): %s %s", in, ref.Code, ref.Why)
	}
	return q
}

func TestMemorySearchEncryptedMixedRotationAndCollision(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)

	ringV1 := mustRing(t, "v1", 0x11, nil)
	ringV2 := mustRing(t, "v2", 0x22, map[string]byte{"v1": 0x11})

	auth := postgres.NewAuthRepo(pool)
	alice, err := auth.CreateUser(ctx, domain.User{Login: "alice_enc", DisplayName: "Alice", Email: "alice-enc@example.test", State: "active"})
	if err != nil {
		t.Fatalf("create alice: %v", err)
	}
	bob, err := auth.CreateUser(ctx, domain.User{Login: "bob_enc", DisplayName: "Bob", Email: "bob-enc@example.test", State: "active"})
	if err != nil {
		t.Fatalf("create bob: %v", err)
	}
	var orgID, teamID int64
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ('Crypto Org') RETURNING id`).Scan(&orgID); err != nil {
		t.Fatalf("create org: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO teams (organization_id, name) VALUES ($1, 'Crypto Team') RETURNING id`, orgID).Scan(&teamID); err != nil {
		t.Fatalf("create team: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, alice.ID); err != nil {
		t.Fatalf("add team member: %v", err)
	}
	machRepo := postgres.NewMachineRepo(pool)
	aliceMach, err := machRepo.CreateMachine(ctx, domain.Machine{OwnerUserID: alice.ID, Name: "alice-box", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create alice machine: %v", err)
	}
	bobMach, err := machRepo.CreateMachine(ctx, domain.Machine{OwnerUserID: bob.ID, Name: "bob-box", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create bob machine: %v", err)
	}
	sessRepo := postgres.NewSessionRepo(pool)
	aliceAgent, err := sessRepo.GetOrCreateAgent(ctx, aliceMach.ID, "claude", "alice-agent", "odea", now)
	if err != nil {
		t.Fatalf("create alice agent: %v", err)
	}
	bobAgent, err := sessRepo.GetOrCreateAgent(ctx, bobMach.ID, "claude", "bob-agent", "odea", now)
	if err != nil {
		t.Fatalf("create bob agent: %v", err)
	}

	aliceScope := domain.OwnerSearchMarkScope(alice.ID)
	bobScope := domain.OwnerSearchMarkScope(bob.ID)
	teamScope := domain.TeamSearchMarkScope(teamID)

	var plainThread, encThreadV1, teamThreadV2, joinableEncThread, bobThread int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, goal, created_by, scope, owner_user_id, last_activity_at)
		VALUES ('Plain thread', 'Ship zebra plain', $1, 'personal', $2, $3) RETURNING id
	`, aliceAgent.ID, alice.ID, now.Add(1*time.Minute)).Scan(&plainThread); err != nil {
		t.Fatalf("insert plain thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id, last_activity_at)
		VALUES ('placeholder', $1, 'personal', $2, $3) RETURNING id
	`, aliceAgent.ID, alice.ID, now.Add(2*time.Minute)).Scan(&encThreadV1); err != nil {
		t.Fatalf("insert encThreadV1: %v", err)
	}
	sealThread := func(tid int64, ring domain.SecretKeyRing, sc domain.SearchMarkScope, subject, goal, conclusion string) {
		sSubj := mustSealText(t, ring, domain.ThreadContentScope("threads", "subject", tid), subject)
		sGoal := mustSealText(t, ring, domain.ThreadContentScope("threads", "goal", tid), goal)
		sConc := mustSealText(t, ring, domain.ThreadContentScope("threads", "conclusion", tid), conclusion)
		marks := mustMarks(t, ring, sc, subject, goal, conclusion)
		if _, err := pool.Exec(ctx, `
			UPDATE threads SET subject = $2, goal = $3, conclusion = $4, content_key_id = $5, search_marks = $6 WHERE id = $1
		`, tid, sSubj.Value, sGoal.Value, sConc.Value, sSubj.KeyID, marks); err != nil {
			t.Fatalf("seal thread %d: %v", tid, err)
		}
	}
	sealThread(encThreadV1, ringV1, aliceScope, "Encrypted V1 thread", "Ship the giraffe", "The zebra arrived")

	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, team_id, last_activity_at)
		VALUES ('placeholder', $1, 'team', $2, $3) RETURNING id
	`, aliceAgent.ID, teamID, now.Add(3*time.Minute)).Scan(&teamThreadV2); err != nil {
		t.Fatalf("insert teamThreadV2: %v", err)
	}
	sealThread(teamThreadV2, ringV2, teamScope, "Team V2 thread", "Coordinate okapi", "Team zebra ready")

	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id, access, last_activity_at)
		VALUES ('placeholder', $1, 'personal', $2, 'free', $3) RETURNING id
	`, aliceAgent.ID, alice.ID, now.Add(4*time.Minute)).Scan(&joinableEncThread); err != nil {
		t.Fatalf("insert joinableEncThread: %v", err)
	}
	sealThread(joinableEncThread, ringV2, aliceScope, "Open Encrypted Thread", "Open goal", "Open done")

	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id, last_activity_at)
		VALUES ('placeholder', $1, 'personal', $2, $3) RETURNING id
	`, bobAgent.ID, bob.ID, now.Add(5*time.Minute)).Scan(&bobThread); err != nil {
		t.Fatalf("insert bobThread: %v", err)
	}
	sealThread(bobThread, ringV2, bobScope, "Bob private thread", "Bob zebra goal", "Bob done")

	for _, tid := range []int64{plainThread, encThreadV1, teamThreadV2} {
		if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, tid, aliceAgent.ID); err != nil {
			t.Fatalf("add participant %d: %v", tid, err)
		}
	}

	insertMsg := func(tid int64, ownerID, tmID *int64, agentID int64, ring *domain.SecretKeyRing, sc domain.SearchMarkScope, content string, at time.Time, extraMarks []int64) int64 {
		var id int64
		if ring == nil {
			if err := pool.QueryRow(ctx, `
				INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, created_at)
				VALUES ($1, $2, $3, 'message', $4, $5, $6) RETURNING id
			`, tid, ownerID, tmID, agentID, content, at).Scan(&id); err != nil {
				t.Fatalf("insert plain msg: %v", err)
			}
			return id
		}
		sealed := mustSealText(t, *ring, domain.ThreadContentScope("messages", "content", tid), content)
		marks := mustMarks(t, *ring, sc, content)
		marks = append(marks, extraMarks...)
		if err := pool.QueryRow(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, content_key_id, search_marks, created_at)
			VALUES ($1, $2, $3, 'message', $4, $5, $6, $7, $8) RETURNING id
		`, tid, ownerID, tmID, agentID, sealed.Value, sealed.KeyID, marks, at).Scan(&id); err != nil {
			t.Fatalf("insert enc msg: %v", err)
		}
		return id
	}

	msgPlain := insertMsg(plainThread, &alice.ID, nil, aliceAgent.ID, nil, aliceScope, "Plain zebra message", now.Add(10*time.Minute), nil)
	msgEncV1 := insertMsg(encThreadV1, &alice.ID, nil, aliceAgent.ID, &ringV1, aliceScope, "Le ZÈBRA chiffré en v1 et colonne session_id", now.Add(11*time.Minute), nil)
	msgEncV2 := insertMsg(teamThreadV2, nil, &teamID, aliceAgent.ID, &ringV2, teamScope, "Team zebra v2 with a/b.go", now.Add(12*time.Minute), nil)
	zebraAliceV2Marks := mustMarks(t, ringV2, aliceScope, "zebra")
	insertMsg(encThreadV1, &alice.ID, nil, aliceAgent.ID, &ringV2, aliceScope, "elephant collision candidate", now.Add(13*time.Minute), zebraAliceV2Marks)
	insertMsg(encThreadV1, &alice.ID, nil, aliceAgent.ID, &ringV2, aliceScope, "session then colonne wrong order", now.Add(14*time.Minute), nil)
	insertMsg(joinableEncThread, &alice.ID, nil, aliceAgent.ID, &ringV2, aliceScope, "zebra in open encrypted thread", now.Add(15*time.Minute), nil)
	insertMsg(joinableEncThread, &alice.ID, nil, aliceAgent.ID, &ringV2, aliceScope, "elephant false positive in joinable", now.Add(16*time.Minute), zebraAliceV2Marks)
	insertMsg(bobThread, &bob.ID, nil, bobAgent.ID, &ringV2, bobScope, "bob zebra secret", now.Add(17*time.Minute), nil)

	var sharedDeckID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO decks (thread_id, title, owner_agent, state, created_at)
		VALUES ($1, 'Shared encrypted doc', $2, 'ready', $3) RETURNING id
	`, encThreadV1, aliceAgent.ID, now.Add(18*time.Minute)).Scan(&sharedDeckID); err != nil {
		t.Fatalf("insert deck: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin) VALUES ($1, $2, TRUE), ($1, $3, FALSE) ON CONFLICT DO NOTHING`,
		sharedDeckID, encThreadV1, teamThreadV2); err != nil {
		t.Fatalf("link deck: %v", err)
	}
	blockSealed := mustSealText(t, ringV2, domain.ThreadContentScope("blocks", "content", encThreadV1), "zebra inside shared encrypted block")
	blockMarks := mustMarks(t, ringV2, aliceScope, "zebra inside shared encrypted block")
	if _, err := pool.Exec(ctx, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, content_key_id, search_marks, version, created_by, owner_agent, updated_by, updated_at)
		VALUES ($1, $2, 1, 'text', $3, $4, $5, 1, $6, $6, $6, $7)
	`, sharedDeckID, encThreadV1, blockSealed.Value, blockSealed.KeyID, blockMarks, aliceAgent.ID, now.Add(18*time.Minute)); err != nil {
		t.Fatalf("insert enc block: %v", err)
	}

	searchRepo := postgres.NewMemorySearchRepo(pool, ringV2)
	scope := memoryports.SearchScope{
		ThreadIDs: []int64{plainThread, encThreadV1, teamThreadV2},
		AgentID:   aliceAgent.ID,
	}

	msgMatches, err := searchRepo.FindMatches(ctx, scope, mustQuery(t, domain.MemorySearchInput{Text: "zebra", Scope: "messages", Limit: 10}))
	if err != nil {
		t.Fatalf("FindMatches(messages): %v", err)
	}
	gotMsgIDs := make([]int64, 0, len(msgMatches))
	for _, m := range msgMatches {
		gotMsgIDs = append(gotMsgIDs, m.ID)
	}
	if want := []int64{msgEncV2, msgEncV1, msgPlain}; !slices.Equal(gotMsgIDs, want) {
		t.Fatalf("messages found = %v, want %v (plain+v1+v2 without collision)", gotMsgIDs, want)
	}
	if msgMatches[0].ThreadSubject != "Team V2 thread" || msgMatches[1].ThreadSubject != "Encrypted V1 thread" {
		t.Fatalf("thread subjects not decrypted: %+v", msgMatches)
	}

	var pagedIDs []int64
	qPage := mustQuery(t, domain.MemorySearchInput{Text: "zebra", Scope: "messages", Limit: 2})
	for range 4 {
		page, err := searchRepo.FindMatches(ctx, scope, qPage)
		if err != nil {
			t.Fatalf("FindMatches page: %v", err)
		}
		for _, m := range page {
			pagedIDs = append(pagedIDs, m.ID)
		}
		if len(page) < qPage.Limit {
			break
		}
		cur := page[len(page)-1].Cursor()
		qPage.Before = &cur
	}
	if want := []int64{msgEncV2, msgEncV1, msgPlain}; !slices.Equal(pagedIDs, want) {
		t.Fatalf("paged mixed messages = %v, want %v", pagedIDs, want)
	}

	phraseHits, err := searchRepo.FindMatches(ctx, scope, mustQuery(t, domain.MemorySearchInput{Text: `"colonne session_id"`, Scope: "messages", Limit: 10}))
	if err != nil || len(phraseHits) != 1 || phraseHits[0].ID != msgEncV1 {
		t.Fatalf("exact phrase hits = %+v, err = %v", phraseHits, err)
	}
	wrongOrderHits, err := searchRepo.FindMatches(ctx, scope, mustQuery(t, domain.MemorySearchInput{Text: `"session colonne"`, Scope: "messages", Limit: 10}))
	if err != nil || len(wrongOrderHits) != 0 {
		t.Fatalf("wrong order phrase must return 0, got %+v, err = %v", wrongOrderHits, err)
	}

	sharedScope := memoryports.SearchScope{ThreadIDs: []int64{teamThreadV2}, AgentID: aliceAgent.ID}
	docHits, err := searchRepo.FindMatches(ctx, sharedScope, mustQuery(t, domain.MemorySearchInput{Text: "zebra", Scope: "documents", Limit: 10}))
	if err != nil || len(docHits) != 1 || docHits[0].ID != sharedDeckID || docHits[0].ThreadID != teamThreadV2 || docHits[0].ThreadSubject != "Team V2 thread" {
		t.Fatalf("shared encrypted doc hits = %+v, err = %v", docHits, err)
	}

	threadHits, err := searchRepo.FindMatches(ctx, scope, mustQuery(t, domain.MemorySearchInput{Text: "zebra", Scope: "threads", Limit: 10}))
	if err != nil || len(threadHits) != 3 {
		t.Fatalf("threads found = %+v, err = %v, want 3 (plain+v1+team v2)", threadHits, err)
	}

	joinScope := memoryports.SearchScope{ThreadIDs: []int64{plainThread, encThreadV1, joinableEncThread}, AgentID: aliceAgent.ID}
	joinable, err := searchRepo.CountJoinable(ctx, joinScope, mustQuery(t, domain.MemorySearchInput{Text: "zebra", Limit: 10}))
	if err != nil || len(joinable) != 1 || joinable[0].ThreadID != joinableEncThread || joinable[0].Matches != 1 || joinable[0].Subject != "Open Encrypted Thread" {
		t.Fatalf("CountJoinable = %+v, err = %v", joinable, err)
	}

	subjects, err := searchRepo.ThreadSubjects(ctx, []int64{plainThread, encThreadV1, teamThreadV2})
	if err != nil || subjects[encThreadV1] != "Encrypted V1 thread" || subjects[teamThreadV2] != "Team V2 thread" || subjects[plainThread] != "Plain thread" {
		t.Fatalf("ThreadSubjects = %+v, err = %v", subjects, err)
	}

	var plainRegID, encRegV1ID, encCardV2ID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO decisions (thread_id, kind, text, author_agent, created_at)
		VALUES ($1, 'decision', 'Keep plain postgres', $2, $3) RETURNING id
	`, plainThread, aliceAgent.ID, now.Add(20*time.Minute)).Scan(&plainRegID); err != nil {
		t.Fatalf("insert plain decision: %v", err)
	}
	regSealed := mustSealText(t, ringV1, domain.ThreadContentScope("decisions", "text", encThreadV1), "Keep encrypted postgres v1")
	regMarks := mustMarks(t, ringV1, aliceScope, "Keep encrypted postgres v1")
	if err := pool.QueryRow(ctx, `
		INSERT INTO decisions (thread_id, kind, text, content_key_id, search_marks, author_agent, created_at)
		VALUES ($1, 'decision', $2, $3, $4, $5, $6) RETURNING id
	`, encThreadV1, regSealed.Value, regSealed.KeyID, regMarks, aliceAgent.ID, now.Add(21*time.Minute)).Scan(&encRegV1ID); err != nil {
		t.Fatalf("insert enc decision: %v", err)
	}
	cardQ := mustSealText(t, ringV2, domain.ThreadContentScope("messages", "content", encThreadV1), "Which store for encryption?")
	cardAns := mustSealText(t, ringV2, domain.ThreadContentScope("messages", "answer_text", encThreadV1), "confirmed choice")
	rawOpts, _ := json.Marshal([]string{"postgres", "sqlite"})
	cardOpts, err := domain.SealContentJSON(ringV2, domain.ThreadContentScope("messages", "options", encThreadV1), rawOpts)
	if err != nil {
		t.Fatalf("SealContentJSON: %v", err)
	}
	cardMarks := mustMarks(t, ringV2, aliceScope, "Which store for encryption?", "confirmed choice", "postgres", "sqlite")
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answer_text, answered_at, content_key_id, search_marks, created_at)
		VALUES ($1, $2, 'request', $3, $4, $5::jsonb, '[0]'::jsonb, $6, $7, $8, $9, $7) RETURNING id
	`, encThreadV1, alice.ID, aliceAgent.ID, cardQ.Value, cardOpts.Value, cardAns.Value, now.Add(22*time.Minute), cardQ.KeyID, cardMarks).Scan(&encCardV2ID); err != nil {
		t.Fatalf("insert enc card: %v", err)
	}

	decRepo := postgres.NewMemoryDecisionsRepo(pool, ringV2)
	pgRecs, err := decRepo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID:  alice.ID,
		ViewerAgentID: aliceAgent.ID,
		Terms:         mustQuery(t, domain.MemorySearchInput{Text: "postgres"}).Terms,
		Limit:         10,
	})
	if err != nil || len(pgRecs) != 3 {
		t.Fatalf("decisions search(postgres) = %d records (%+v), err = %v, want 3", len(pgRecs), pgRecs, err)
	}
	if pgRecs[0].Card == nil || pgRecs[0].Card.MessageID != encCardV2ID ||
		pgRecs[1].Register == nil || pgRecs[1].Register.ID != encRegV1ID ||
		pgRecs[2].Register == nil || pgRecs[2].Register.ID != plainRegID {
		t.Fatalf("unexpected decision order/content: %+v", pgRecs)
	}
	sqliteRecs, err := decRepo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID:  alice.ID,
		ViewerAgentID: aliceAgent.ID,
		Terms:         mustQuery(t, domain.MemorySearchInput{Text: "sqlite"}).Terms,
		Limit:         10,
	})
	if err != nil || len(sqliteRecs) != 0 {
		t.Fatalf("unchosen option sqlite must not match encrypted card, got %+v, err = %v", sqliteRecs, err)
	}
	allDecs, err := decRepo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID:  alice.ID,
		ViewerAgentID: aliceAgent.ID,
		Limit:         10,
	})
	if err != nil || len(allDecs) != 3 || allDecs[0].Card.Question != "Which store for encryption?" || allDecs[1].Register.Text != "Keep encrypted postgres v1" {
		t.Fatalf("list decisions without terms = %+v, err = %v", allDecs, err)
	}

	assertSearchMarksGINPlan(ctx, t, pool, aliceScope, ringV2)
}

func assertSearchMarksGINPlan(ctx context.Context, t *testing.T, pool *pgxpool.Pool, scope domain.SearchMarkScope, ring domain.SecretKeyRing) {
	t.Helper()
	marks, err := domain.QuerySearchMarks(ring, ring.ActiveKeyID, scope, mustQuery(t, domain.MemorySearchInput{Text: "zebra"}).Terms)
	if err != nil {
		t.Fatalf("QuerySearchMarks: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off; SET LOCAL enable_indexscan = off`); err != nil {
		t.Fatalf("set: %v", err)
	}
	rows, err := tx.Query(ctx, `
		EXPLAIN SELECT id FROM messages
		WHERE content_key_id IS NOT NULL AND search_marks IS NOT NULL AND search_marks @> $1::bigint[]`, marks)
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
	if !strings.Contains(plan.String(), "ix_messages_search_marks") {
		t.Fatalf("expected GIN index ix_messages_search_marks in plan:\n%s", plan.String())
	}
}
