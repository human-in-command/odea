package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	memoryports "odea/server/internal/ports/memory"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

type docEncFixture struct {
	pool      *pgxpool.Pool
	userID    int64
	humanID   int64
	agentID   int64
	sessionID int64
	threadA   int64
	threadB   int64
	now       time.Time
}

func seedDocEncFixture(t *testing.T, ctx context.Context) docEncFixture {
	t.Helper()
	pool := testpg.NewDatabase(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	auth := postgres.NewAuthRepo(pool)
	owner, err := auth.CreateUser(ctx, domain.User{Login: "docenc", DisplayName: "Doc Enc", Email: "docenc@example.test", State: "active"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machRepo := postgres.NewMachineRepo(pool)
	mach, err := machRepo.CreateMachine(ctx, domain.Machine{OwnerUserID: owner.ID, Name: "docbox", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	sessRepo := postgres.NewSessionRepo(pool)
	agent, err := sessRepo.GetOrCreateAgent(ctx, mach.ID, "claude", "doc-agent", "odea", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	var humanID, sessionID, threadA, threadB int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, $2, 'docenc', 'human', '', $3, $3) RETURNING id
	`, mach.ID, owner.ID, now).Scan(&humanID); err != nil {
		t.Fatalf("create human agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'de001', 'writer', 'claude', 'push', $2, $2) RETURNING id
	`, agent.ID, now).Scan(&sessionID); err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope, last_activity_at)
		VALUES ('Origin Thread', $1, $2, 'personal', $3) RETURNING id
	`, owner.ID, agent.ID, now).Scan(&threadA); err != nil {
		t.Fatalf("create threadA: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope, last_activity_at)
		VALUES ('Shared Thread', $1, $2, 'personal', $3) RETURNING id
	`, owner.ID, agent.ID, now).Scan(&threadB); err != nil {
		t.Fatalf("create threadB: %v", err)
	}
	for _, tid := range []int64{threadA, threadB} {
		for _, pair := range []struct {
			aid int64
			sid *int64
		}{{agent.ID, &sessionID}, {humanID, nil}} {
			if _, err := pool.Exec(ctx, `
				INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
				VALUES ($1, $2, $3, 'member', $4)
			`, tid, pair.aid, pair.sid, now); err != nil {
				t.Fatalf("add participant: %v", err)
			}
		}
	}
	return docEncFixture{
		pool:      pool,
		userID:    owner.ID,
		humanID:   humanID,
		agentID:   agent.ID,
		sessionID: sessionID,
		threadA:   threadA,
		threadB:   threadB,
		now:       now,
	}
}

func assertNoPlaintextLeak(t *testing.T, ctx context.Context, pool *pgxpool.Pool, label, query string, args []any, forbidden ...string) {
	t.Helper()
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		t.Fatalf("leak check query %s: %v", label, err)
	}
	defer rows.Close()
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			t.Fatalf("leak check scan %s: %v", label, err)
		}
		for _, rawVal := range vals {
			var text string
			switch typed := rawVal.(type) {
			case string:
				text = typed
			case []byte:
				text = string(typed)
			default:
				encoded, _ := json.Marshal(rawVal)
				text = string(encoded)
			}
			for _, bad := range forbidden {
				if bad != "" && strings.Contains(text, bad) {
					t.Fatalf("%s leaked plaintext %q in raw DB value %q", label, bad, text)
				}
			}
		}
	}
}

func TestDocumentsEncryptionAtRestAndMixedLifecycle(t *testing.T) {
	ctx := context.Background()
	fix := seedDocEncFixture(t, ctx)

	ringV1 := mustRing(t, "v1", 0x41, nil)
	ringV2 := mustRing(t, "v2", 0x42, map[string]byte{"v1": 0x41})
	wrongRing := mustRing(t, "v9", 0x99, nil)

	offContent := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOff, ringV1)
	onV1Content := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	onV2Content := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	wrongContent := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)

	uiV2 := postgres.NewUIRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	uiWrong := postgres.NewUIRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	recallV2 := postgres.NewMemoryRecallRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	orchV2 := postgres.NewOrchestrationRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	workerV2 := postgres.NewWorkerRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	searchV2 := postgres.NewMemorySearchRepo(fix.pool, ringV2)

	plainDoc, err := offContent.CreateDocument(ctx, domain.Document{
		ThreadID:       fix.threadA,
		Title:          "Alpha Plain Spec",
		Content:        "# Plain\n\nPlain baseline paragraph.",
		CreatedBy:      fix.agentID,
		CreatedSession: &fix.sessionID,
		Audience:       "human",
	}, true, "doc-agent@docbox", fix.now)
	if err != nil {
		t.Fatalf("CreateDocument(off): %v", err)
	}

	const (
		sentinelTitle1 = "Orchid Encrypted Architecture"
		sentinelBody1  = "# Heading\n\nOrchid quartz-velvet-9182 initial markdown."
		sentinelTitle2 = "Orchid Revised Architecture"
		sentinelBody2  = "# Heading\n\nOrchid cobalt-lantern-4471 revised markdown."
	)
	encDoc, err := onV1Content.CreateDocument(ctx, domain.Document{
		ThreadID:       fix.threadA,
		Title:          sentinelTitle1,
		Content:        sentinelBody1,
		CreatedBy:      fix.agentID,
		CreatedSession: &fix.sessionID,
		Audience:       "human",
	}, true, "doc-agent@docbox", fix.now.Add(time.Minute))
	if err != nil {
		t.Fatalf("CreateDocument(on v1): %v", err)
	}
	if encDoc.Title != sentinelTitle1 || encDoc.Content != sentinelBody1 || encDoc.Version != 1 {
		t.Fatalf("CreateDocument(on v1) returned (%q, %q, v%d)", encDoc.Title, encDoc.Content, encDoc.Version)
	}

	editedDoc, err := onV1Content.UpdateDocumentVersion(
		ctx, fix.threadA, encDoc.ID, sentinelTitle2, sentinelBody2, nil,
		fix.agentID, &fix.sessionID, "doc-agent@docbox", fix.now.Add(2*time.Minute),
	)
	if err != nil {
		t.Fatalf("UpdateDocumentVersion(on v1): %v", err)
	}
	if editedDoc.Title != sentinelTitle2 || editedDoc.Content != sentinelBody2 || editedDoc.Version != 2 {
		t.Fatalf("UpdateDocumentVersion returned (%q, %q, v%d)", editedDoc.Title, editedDoc.Content, editedDoc.Version)
	}

	assertNoPlaintextLeak(t, ctx, fix.pool, "documents", `SELECT title, content FROM documents WHERE id = $1`, []any{encDoc.ID},
		"Orchid", "quartz-velvet-9182", "cobalt-lantern-4471")
	assertNoPlaintextLeak(t, ctx, fix.pool, "decks", `SELECT title FROM decks WHERE id = $1`, []any{*encDoc.DeckID}, "Orchid")
	assertNoPlaintextLeak(t, ctx, fix.pool, "blocks", `SELECT content, choices::text FROM blocks WHERE deck_id = $1`, []any{*encDoc.DeckID},
		"quartz-velvet-9182", "cobalt-lantern-4471")
	assertNoPlaintextLeak(t, ctx, fix.pool, "block_versions", `
		SELECT bv.content FROM block_versions bv JOIN blocks b ON b.id = bv.block_id WHERE b.deck_id = $1
	`, []any{*encDoc.DeckID}, "quartz-velvet-9182", "cobalt-lantern-4471")

	listed, err := onV2Content.ListDocuments(ctx, fix.threadA, false, 20)
	if err != nil {
		t.Fatalf("ListDocuments(mixed): %v", err)
	}
	if len(listed) != 2 || listed[0].ID != plainDoc.ID || listed[0].Title != "Alpha Plain Spec" ||
		listed[1].ID != encDoc.ID || listed[1].Title != sentinelTitle2 || listed[1].Content != sentinelBody2 {
		t.Fatalf("ListDocuments(mixed) = %+v", listed)
	}
	heads, err := onV2Content.ListDocumentHeads(ctx, fix.threadA, false, 20)
	if err != nil || len(heads) != 2 || heads[1].Title != sentinelTitle2 || heads[1].Content != "" {
		t.Fatalf("ListDocumentHeads = %+v, err=%v", heads, err)
	}

	uiDoc, err := uiV2.GetUIDocument(ctx, encDoc.ID, fix.userID)
	if err != nil || uiDoc.Title != sentinelTitle2 || uiDoc.Content != sentinelBody2 {
		t.Fatalf("GetUIDocument = (%q, %q, %v)", uiDoc.Title, uiDoc.Content, err)
	}
	refs, err := uiV2.ResolveTextRefs(ctx, fix.userID, uiports.UITextRefTargets{DocumentIDs: []int64{encDoc.ID, *encDoc.DeckID}})
	if err != nil {
		t.Fatalf("ResolveTextRefs: %v", err)
	}
	foundDocRef := false
	for _, ref := range refs {
		if ref.Kind == "doc" && ref.ID == encDoc.ID && ref.Title == sentinelTitle2 {
			foundDocRef = true
		}
	}
	if !foundDocRef {
		t.Fatalf("ResolveTextRefs missing decrypted document title: %+v", refs)
	}

	pinned, err := recallV2.PinnedDocuments(ctx, domain.Actor{Kind: domain.ActorOperator, UserID: fix.userID}, fix.threadA)
	if err != nil || len(pinned) != 2 {
		t.Fatalf("PinnedDocuments = %+v, err=%v", pinned, err)
	}
	wantRunes := utf8.RuneCountInString(sentinelBody2)
	matchedPinned := false
	for _, item := range pinned {
		if item.ID == encDoc.ID && item.Title == sentinelTitle2 && item.Runes == wantRunes {
			matchedPinned = true
		}
	}
	if !matchedPinned {
		t.Fatalf("PinnedDocuments did not decrypt title/runes (%d): %+v", wantRunes, pinned)
	}

	inv, err := orchV2.BuildSessionThreadInventory(ctx, fix.sessionID, fix.agentID, fix.now.Add(3*time.Minute))
	if err != nil || len(inv) == 0 {
		t.Fatalf("BuildSessionThreadInventory = %+v, err=%v", inv, err)
	}
	foundInvTitle := false
	for _, threadInv := range inv {
		for _, docSum := range threadInv.PinnedDocs {
			if docSum.Title == sentinelTitle2 {
				foundInvTitle = true
			}
		}
	}
	if !foundInvTitle {
		t.Fatalf("BuildSessionThreadInventory missing decrypted pinned doc title: %+v", inv)
	}

	matches, err := searchV2.FindMatches(ctx, memoryports.SearchScope{
		ThreadIDs: []int64{fix.threadA},
		AgentID:   fix.agentID,
	}, mustQuery(t, domain.MemorySearchInput{Text: "cobalt", Scope: "documents", Limit: 10}))
	if err != nil || len(matches) != 1 || matches[0].Title != sentinelTitle2 || !strings.Contains(matches[0].Text, "cobalt-lantern-4471") {
		t.Fatalf("MemorySearchRepo.FindMatches(encrypted doc) = %+v, err=%v", matches, err)
	}

	if err := onV2Content.UpsertDeckReadFiled(ctx, fix.userID, *encDoc.DeckID, "read", false, fix.now.Add(2*time.Minute)); err != nil {
		t.Fatalf("UpsertDeckReadFiled: %v", err)
	}
	filings, err := workerV2.ListPendingFilings(ctx, fix.now.Add(5*time.Minute))
	if err != nil || len(filings) != 1 || filings[0].DeckTitle != sentinelTitle2 {
		t.Fatalf("ListPendingFilings = %+v, err=%v", filings, err)
	}

	if _, err := onV2Content.UpdateDocumentVersion(
		ctx, fix.threadA, plainDoc.ID, "Alpha Upgraded", "Upgraded encrypted body", nil,
		fix.agentID, &fix.sessionID, "doc-agent@docbox", fix.now.Add(4*time.Minute),
	); err != nil {
		t.Fatalf("upgrade plain doc in mode on: %v", err)
	}
	assertNoPlaintextLeak(t, ctx, fix.pool, "upgraded plain doc", `SELECT title, content FROM documents WHERE id = $1`, []any{plainDoc.ID}, "Alpha Upgraded", "Upgraded encrypted body")

	if _, err := wrongContent.GetDocument(ctx, fix.threadA, encDoc.ID); err == nil {
		t.Fatal("wrongContent.GetDocument must fail on encrypted document")
	}
	if _, err := uiWrong.GetUIDocument(ctx, encDoc.ID, fix.userID); err == nil {
		t.Fatal("uiWrong.GetUIDocument must fail on encrypted document")
	}
}

func TestDecksBlocksProposalsRemarksAndRoundsEncryption(t *testing.T) {
	ctx := context.Background()
	fix := seedDocEncFixture(t, ctx)

	ringV1 := mustRing(t, "v1", 0x51, nil)
	ringV2 := mustRing(t, "v2", 0x52, map[string]byte{"v1": 0x51})
	wrongRing := mustRing(t, "v9", 0x99, nil)

	repoV1 := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	repoV2 := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	wrongRepo := postgres.NewContentRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	uiV2 := postgres.NewUIRepo(fix.pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)

	question1 := "Should we adopt cedar-protocol?"
	deck, err := repoV1.CreateDeck(ctx, domain.Deck{
		ThreadID:       fix.threadA,
		Title:          "Cedar Decision Deck",
		OwnerAgent:     fix.agentID,
		CreatedSession: &fix.sessionID,
		Nature:         "decide",
		Audience:       "human",
		State:          "ready",
		Round:          1,
		Question:       &question1,
		Choices: []domain.DeckChoice{
			{Key: "kept", Label: "Keep Cedar"},
			{Key: "discarded", Label: "Drop Cedar"},
		},
	}, false, "doc-agent@docbox", fix.now)
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	if deck.Title != "Cedar Decision Deck" || deck.Question == nil || *deck.Question != question1 || len(deck.Choices) != 2 {
		t.Fatalf("CreateDeck round-trip mismatch: %+v", deck)
	}

	if _, err := repoV1.AttachDeckToThread(ctx, domain.DeckThreadLink{
		DeckID:            deck.ID,
		ThreadID:          fix.threadB,
		AccessMode:        domain.DeckAccessModeEdit,
		AttachedAt:        fix.now,
		AttachedByAgent:   &fix.agentID,
		AttachedBySession: &fix.sessionID,
	}); err != nil {
		t.Fatalf("AttachDeckToThread: %v", err)
	}

	blkContent := "Cedar panel one amber-spruce-7712"
	blk, err := repoV1.CreateBlock(ctx, domain.Block{
		DeckID:         deck.ID,
		ThreadID:       fix.threadA,
		Position:       1,
		Round:          1,
		Type:           "text",
		Content:        &blkContent,
		CreatedBy:      fix.agentID,
		CreatedSession: &fix.sessionID,
		OwnerAgent:     fix.agentID,
		Choices: []domain.DeckChoice{
			{Key: "kept", Label: "Keep Panel"},
			{Key: "to_redo", Label: "Redo Panel", Resume: true},
		},
	}, fix.now.Add(time.Minute))
	if err != nil {
		t.Fatalf("CreateBlock: %v", err)
	}
	if err := repoV1.RefreshDeckNature(ctx, deck.ID); err != nil {
		t.Fatalf("RefreshDeckNature: %v", err)
	}

	keptStatus := "kept"
	if _, err := repoV1.UpdateBlockStatus(ctx, fix.threadB, blk.ID, &keptStatus, 99, fix.humanID, nil, fix.now.Add(2*time.Minute)); err == nil {
		t.Fatal("expected stale version conflict on UpdateBlockStatus")
	}
	if _, err := repoV1.UpdateBlockStatus(ctx, fix.threadB, blk.ID, &keptStatus, 1, fix.humanID, nil, fix.now.Add(2*time.Minute)); err != nil {
		t.Fatalf("UpdateBlockStatus(v1): %v", err)
	}

	anchorJSON := json.RawMessage(`{"quote":"amber-spruce-7712","start":16,"end":33}`)
	ver := 2
	remark, err := repoV1.CreateBlockRemark(ctx, domain.BlockRemark{
		BlockID:       &blk.ID,
		DeckID:        deck.ID,
		ThreadID:      fix.threadB,
		Round:         1,
		Body:          "Remark maple-cipher-3301",
		ByAgent:       fix.humanID,
		Anchor:        anchorJSON,
		AnchorVersion: &ver,
	}, fix.now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("CreateBlockRemark: %v", err)
	}
	if _, _, err := repoV1.InsertDeckGlobalRemark(ctx, deck.ID, fix.threadA, 1, "Global remark birch-9901", fix.humanID, nil, fix.now.Add(3*time.Minute)); err != nil {
		t.Fatalf("InsertDeckGlobalRemark: %v", err)
	}
	_, parentAnchor, _, foundAnchor, err := repoV2.GetParentBlockRemarkAnchor(ctx, remark.ID, blk.ID)
	if err != nil || !foundAnchor || !strings.Contains(string(parentAnchor), "amber-spruce-7712") {
		t.Fatalf("GetParentBlockRemarkAnchor = (%s, %v, %v)", string(parentAnchor), foundAnchor, err)
	}

	propContent := "Proposed birch-update-5511"
	propReason := "Clarify phrasing willow-8821"
	prop, err := repoV1.CreateBlockProposal(ctx, domain.BlockProposal{
		BlockID:     blk.ID,
		DeckID:      deck.ID,
		ThreadID:    fix.threadB,
		Operation:   "edit",
		Content:     &propContent,
		Reason:      &propReason,
		VersionBase: 2,
		ByAgent:     fix.agentID,
		BySession:   &fix.sessionID,
	}, fix.now.Add(4*time.Minute))
	if err != nil {
		t.Fatalf("CreateBlockProposal: %v", err)
	}
	rejReason := "Keep original wording alder-6612"
	if err := repoV2.RejectBlockProposal(ctx, prop.ID, fix.humanID, nil, fix.now.Add(5*time.Minute), &rejReason); err != nil {
		t.Fatalf("RejectBlockProposal: %v", err)
	}
	detail, err := repoV2.GetProposalDetail(ctx, fix.threadB, prop.ID)
	if err != nil || detail.Proposal.Content == nil || *detail.Proposal.Content != propContent ||
		detail.Proposal.Reason == nil || *detail.Proposal.Reason != propReason ||
		detail.Proposal.DecisionReason == nil || *detail.Proposal.DecisionReason != rejReason ||
		detail.BaseContent == nil || *detail.BaseContent != blkContent {
		t.Fatalf("GetProposalDetail = %+v, err=%v", detail, err)
	}

	if err := repoV2.SetDeckStateOnFeedbackSend(ctx, fix.userID, deck.ID, "reviewed", fix.now.Add(6*time.Minute)); err != nil {
		t.Fatalf("SetDeckStateOnFeedbackSend: %v", err)
	}
	openedNext, err := repoV2.OpenNextRoundIfReviewed(ctx, deck.ID)
	if err != nil || !openedNext {
		t.Fatalf("OpenNextRoundIfReviewed = (%v, %v)", openedNext, err)
	}
	question2 := "Second round question spruce-2209"
	if err := repoV2.SetDeckQuestion(ctx, deck.ID, &question2); err != nil {
		t.Fatalf("SetDeckQuestion: %v", err)
	}
	v3Content := "Round two text pine-7744"
	v3Choices, _ := domain.EncodeBlockChoices([]domain.DeckChoice{
		{Key: "kept", Label: "Approve V2"},
		{Key: "discarded", Label: "Reject V2"},
	})
	editUpd := contentports.BlockEditUpdate{
		BlockID: blk.ID, Content: &v3Content, Version: 3, AgentID: fix.agentID, SessionID: &fix.sessionID,
		At: fix.now.Add(7 * time.Minute), ChoicesRaw: v3Choices,
	}
	if err := repoV2.UpdateBlockEdit(ctx, editUpd); err != nil {
		t.Fatalf("UpdateBlockEdit: %v", err)
	}
	if err := repoV2.InsertBlockEditVersion(ctx, editUpd, 2, 1, false); err != nil {
		t.Fatalf("InsertBlockEditVersion: %v", err)
	}

	assertNoPlaintextLeak(t, ctx, fix.pool, "decks", `SELECT title, question, choice::text FROM decks WHERE id = $1`, []any{deck.ID},
		"Cedar", "spruce-2209", "Keep Cedar")
	assertNoPlaintextLeak(t, ctx, fix.pool, "deck_rounds", `SELECT title, question, panels::text FROM deck_rounds WHERE deck_id = $1`, []any{deck.ID},
		"Cedar", "cedar-protocol", "Keep Panel")
	assertNoPlaintextLeak(t, ctx, fix.pool, "blocks", `SELECT content, choices::text FROM blocks WHERE id = $1`, []any{blk.ID},
		"pine-7744", "Approve V2")
	assertNoPlaintextLeak(t, ctx, fix.pool, "block_versions", `SELECT content FROM block_versions WHERE block_id = $1`, []any{blk.ID},
		"amber-spruce-7712", "pine-7744")
	assertNoPlaintextLeak(t, ctx, fix.pool, "block_proposals", `SELECT content, reason, decision_reason FROM block_proposals WHERE id = $1`, []any{prop.ID},
		"birch-update-5511", "willow-8821", "alder-6612")
	assertNoPlaintextLeak(t, ctx, fix.pool, "block_remarks", `SELECT body, anchor::text FROM block_remarks WHERE deck_id = $1`, []any{deck.ID},
		"maple-cipher-3301", "amber-spruce-7712", "birch-9901")

	r1Deck, _, err := repoV2.GetDeckForRound(ctx, fix.threadB, deck.ID, false, 1)
	if err != nil {
		t.Fatalf("GetDeckForRound(1): %v", err)
	}
	if r1Deck.Title != "Cedar Decision Deck" || r1Deck.Question == nil || *r1Deck.Question != question1 ||
		len(r1Deck.Blocks) != 1 || r1Deck.Blocks[0].Content == nil || *r1Deck.Blocks[0].Content != blkContent ||
		len(r1Deck.Blocks[0].Choices) != 2 || r1Deck.Blocks[0].Choices[0].Label != "Keep Panel" {
		t.Fatalf("GetDeckForRound(1) mismatch: %+v", r1Deck)
	}
	vRead, err := repoV2.ListVersionsRead(ctx, map[int64]int{deck.ID: 1})
	if err != nil || vRead[deck.ID].Title != "Cedar Decision Deck" || len(vRead[deck.ID].Blocks) != 1 ||
		vRead[deck.ID].Blocks[0].Content == nil || *vRead[deck.ID].Blocks[0].Content != blkContent {
		t.Fatalf("ListVersionsRead(1) = %+v, err=%v", vRead[deck.ID], err)
	}

	inbox, err := repoV2.ListDeckInboxRows(ctx, fix.userID, &fix.threadB, nil, domain.DeckInboxScopeAll)
	if err != nil || len(inbox) != 1 || inbox[0].Title != "Cedar Decision Deck" || inbox[0].Question == nil || *inbox[0].Question != question2 {
		t.Fatalf("ListDeckInboxRows = %+v, err=%v", inbox, err)
	}
	if _, err := repoV2.ListDeckToReviewBlocks(ctx, []int64{deck.ID}); err != nil {
		t.Fatalf("ListDeckToReviewBlocks: %v", err)
	}
	previews, err := repoV2.ListDeckPreviewBlocks(ctx, []int64{deck.ID})
	if err != nil || len(previews) != 1 || previews[0].Content != v3Content {
		t.Fatalf("ListDeckPreviewBlocks = %+v, err=%v", previews, err)
	}
	turnFacts, err := repoV2.ListDeckTurnFacts(ctx, []int64{deck.ID})
	if err != nil || len(turnFacts[deck.ID].Blocks) != 1 || *turnFacts[deck.ID].Blocks[0].Content != v3Content {
		t.Fatalf("ListDeckTurnFacts = %+v, err=%v", turnFacts[deck.ID], err)
	}
	prepBlocks, err := repoV2.ListDeckPreparationBlocks(ctx, []int64{deck.ID})
	if err != nil || len(prepBlocks[deck.ID]) != 1 || *prepBlocks[deck.ID][0].Content != v3Content || len(prepBlocks[deck.ID][0].Choices) != 2 {
		t.Fatalf("ListDeckPreparationBlocks = %+v, err=%v", prepBlocks[deck.ID], err)
	}
	hist, err := uiV2.ListForYouHistoryEntries(ctx, fix.userID, false, 20, fix.now.Add(8*time.Minute))
	if err != nil {
		t.Fatalf("ListForYouHistoryEntries: %v", err)
	}
	foundHist := false
	for _, entry := range hist {
		if entry.ID == deck.ID && entry.Title == "Cedar Decision Deck" && entry.Summary == question2 {
			foundHist = true
		}
	}
	if !foundHist {
		t.Fatalf("ListForYouHistoryEntries missing decrypted deck entry: %+v", hist)
	}

	if _, err := wrongRepo.GetDeck(ctx, fix.threadA, deck.ID, false); err == nil {
		t.Fatal("wrongRepo.GetDeck must fail")
	}
	if _, err := wrongRepo.ListBlockVersions(ctx, blk.ID); err == nil {
		t.Fatal("wrongRepo.ListBlockVersions must fail")
	}
	if _, err := wrongRepo.GetProposalDetail(ctx, fix.threadA, prop.ID); err == nil {
		t.Fatal("wrongRepo.GetProposalDetail must fail")
	}
	if _, err := wrongRepo.GetRemarkForResolution(ctx, fix.threadA, remark.ID); err == nil {
		t.Fatal("wrongRepo.GetRemarkForResolution must fail")
	}
	if _, err := wrongRepo.ListVersionsRead(ctx, map[int64]int{deck.ID: 1}); err == nil {
		t.Fatal("wrongRepo.ListVersionsRead must fail")
	}
}
