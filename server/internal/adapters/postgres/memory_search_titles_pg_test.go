package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

func titleSearchRepo(mode domain.ContentEncryptionMode, fix docEncFixture, ring domain.SecretKeyRing) *postgres.ContentRepo {
	return postgres.NewContentRepo(fix.pool).WithContentEncryption(mode, ring)
}

func titleDocument(ctx context.Context, t *testing.T, repo *postgres.ContentRepo, fix docEncFixture, title, body string) domain.Document {
	t.Helper()
	doc, err := repo.CreateDocument(ctx, domain.Document{
		ThreadID:       fix.threadA,
		Title:          title,
		Content:        body,
		CreatedBy:      fix.agentID,
		CreatedSession: &fix.sessionID,
		Audience:       "human",
	}, false, "doc-agent@docbox", fix.now)
	if err != nil {
		t.Fatalf("CreateDocument(%q): %v", title, err)
	}
	return doc
}

func assertDocumentHits(ctx context.Context, t *testing.T, fix docEncFixture, ring domain.SecretKeyRing, threadID int64, text string, want ...int64) {
	t.Helper()
	matches, err := postgres.NewMemorySearchRepo(fix.pool, ring).FindMatches(ctx,
		memoryports.SearchScope{ThreadIDs: []int64{threadID}, AgentID: fix.agentID, SessionID: fix.sessionID},
		mustQuery(t, domain.MemorySearchInput{Text: text, Scope: "documents", Limit: 10}))
	if err != nil {
		t.Fatalf("FindMatches(%q): %v", text, err)
	}
	var got []int64
	for _, match := range matches {
		got = append(got, match.ID)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("search %q in thread %d = decks %v, want %v", text, threadID, got, want)
	}
}

func assertTitleCountedOnce(ctx context.Context, t *testing.T, fix docEncFixture, ring domain.SecretKeyRing, deckID int64) {
	t.Helper()
	var open int64
	if err := fix.pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope, access, last_activity_at)
		VALUES ('Open Thread', $1, $2, 'personal', 'free', $3) RETURNING id
	`, fix.userID, fix.agentID, fix.now).Scan(&open); err != nil {
		t.Fatalf("create open thread: %v", err)
	}
	if _, err := fix.pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin) VALUES ($1, $2, FALSE)`, deckID, open); err != nil {
		t.Fatalf("link deck %d: %v", deckID, err)
	}
	counted, err := postgres.NewMemorySearchRepo(fix.pool, ring).CountJoinable(ctx,
		memoryports.SearchScope{ThreadIDs: []int64{open}, AgentID: fix.agentID, SessionID: fix.sessionID},
		mustQuery(t, domain.MemorySearchInput{Text: "tamarind", Scope: "documents", Limit: 10}))
	if err != nil {
		t.Fatalf("CountJoinable: %v", err)
	}
	if len(counted) != 1 || counted[0].Matches != 1 {
		t.Errorf("joinable title and panel matches = %+v, want one thread with one match", counted)
	}
}

func runTitleBackground(ctx context.Context, t *testing.T, fix docEncFixture, ring domain.SecretKeyRing) {
	t.Helper()
	repo := titleSearchRepo(domain.ContentEncryptionOn, fix, ring)
	pass := contentapp.NewReencryptor(postgres.NewTxManager(fix.pool), repo, ring).
		WithCredentialStore(repo).
		WithContentStore(repo).
		WithTarget(domain.ContentReencryptTargetEncrypt)
	for range 20 {
		changed, err := pass.RunNextBatch(ctx)
		if err != nil {
			t.Fatalf("RunNextBatch: %v", err)
		}
		if changed == 0 {
			return
		}
	}
	t.Fatal("background task never settles")
}

func TestMemorySearchFindsEncryptedDocumentTitles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	fix := seedDocEncFixture(t, ctx)
	ringV1 := mustRing(t, "v1", 0x41, nil)
	ringBoth := mustRing(t, "v2", 0x42, map[string]byte{"v1": 0x41})
	ringV2 := mustRing(t, "v2", 0x42, nil)
	onV1 := titleSearchRepo(domain.ContentEncryptionOn, fix, ringV1)

	doc := titleDocument(ctx, t, onV1, fix, "Heliotrope charter", "Nothing about its name.")
	deckID := *doc.DeckID
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "heliotrope", deckID)
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "helio", deckID)
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadB, "heliotrope")

	both := titleDocument(ctx, t, onV1, fix, "Tamarind notes", "The tamarind harvest.")
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "tamarind", *both.DeckID)

	if _, err := onV1.UpdateDocumentVersion(ctx, fix.threadA, doc.ID, "Periwinkle charter", "Nothing about its name.", nil,
		fix.agentID, &fix.sessionID, "doc-agent@docbox", fix.now.Add(time.Minute)); err != nil {
		t.Fatalf("UpdateDocumentVersion: %v", err)
	}
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "periwinkle", deckID)
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "heliotrope")

	panelled, err := onV1.CreateDeck(ctx, domain.Deck{
		ThreadID:       fix.threadA,
		Title:          "Marigold review",
		OwnerAgent:     fix.agentID,
		CreatedSession: &fix.sessionID,
	}, false, "doc-agent@docbox", fix.now)
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "marigold", panelled.ID)

	assertTitleCountedOnce(ctx, t, fix, ringV1, *both.DeckID)

	plain := titleDocument(ctx, t, titleSearchRepo(domain.ContentEncryptionOff, fix, ringV1), fix, "Saffron ledger", "Plain body.")
	runTitleBackground(ctx, t, fix, ringV1)
	assertDocumentHits(ctx, t, fix, ringV1, fix.threadA, "saffron", *plain.DeckID)

	assertDocumentHits(ctx, t, fix, ringBoth, fix.threadA, "periwinkle", deckID)
	runTitleBackground(ctx, t, fix, ringBoth)
	assertDocumentHits(ctx, t, fix, ringV2, fix.threadA, "periwinkle", deckID)
	assertDocumentHits(ctx, t, fix, ringV2, fix.threadA, "saffron", *plain.DeckID)

	if _, err := fix.pool.Exec(ctx, `UPDATE decks SET search_marks = NULL`); err != nil {
		t.Fatalf("forget title marks: %v", err)
	}
	runTitleBackground(ctx, t, fix, ringV2)
	assertDocumentHits(ctx, t, fix, ringV2, fix.threadA, "periwinkle", deckID)
}
