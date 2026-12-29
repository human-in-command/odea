package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

type msgEncFixture struct {
	pool     *pgxpool.Pool
	userID   int64
	machID   int64
	humanID  int64
	agentID  int64
	sessID   int64
	threadID int64
	deckID   int64
	now      time.Time
}

func seedMsgEncFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool) msgEncFixture {
	t.Helper()
	now := time.Date(2026, 12, 29, 3, 0, 0, 0, time.UTC)
	userID := pgSeedOne(t, ctx, pool, `INSERT INTO users (login, display_name, email, state) VALUES ('enc_alice', 'Alice', 'enc-alice@example.test', 'active') RETURNING id`)
	machID := pgSeedOne(t, ctx, pool, `INSERT INTO machines (owner_user_id, name, kind, created_at) VALUES ($1, 'enc-box', 'machine', $2) RETURNING id`, userID, now)
	humanID := pgSeedOne(t, ctx, pool, `INSERT INTO agents (machine_id, agent_type, name, repo, user_id, created_at, last_seen_at) VALUES ($1, 'human', 'enc_alice', 'aucun', $2, $3, $3) RETURNING id`, machID, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at) VALUES ($1, 'claude', 'worker', 'odea', $2, $2) RETURNING id`, machID, now)
	sessID := pgSeedOne(t, ctx, pool, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'enc01', 'claude', 'push', $2, $2) RETURNING id`, agentID, now)
	threadID := pgSeedOne(t, ctx, pool, `INSERT INTO threads (subject, created_by, state, scope, owner_user_id, created_at, last_activity_at) VALUES ('Encryption thread', $1, 'open', 'personal', $2, $3, $3) RETURNING id`, agentID, userID, now)
	pgExec(t, ctx, pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from) VALUES ($1, $2, NULL, 'member', $3, 0), ($1, $4, $5, 'creator', $3, 0)`,
		threadID, humanID, now, agentID, sessID)
	deckID := pgSeedOne(t, ctx, pool, `INSERT INTO decks (thread_id, title, owner_agent, state, created_at) VALUES ($1, 'Encrypted Deck', $2, 'ready', $3) RETURNING id`, threadID, agentID, now)
	return msgEncFixture{
		pool:     pool,
		userID:   userID,
		machID:   machID,
		humanID:  humanID,
		agentID:  agentID,
		sessID:   sessID,
		threadID: threadID,
		deckID:   deckID,
		now:      now,
	}
}

func assertNoPlaintextInMessageRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, msgID int64, needles ...string) {
	t.Helper()
	var (
		content         string
		summary         *string
		options         []byte
		evidence        []byte
		eventData       []byte
		answerText      *string
		withdrawnReason *string
		deletedReason   *string
		keyID           *string
	)
	if err := pool.QueryRow(ctx, `
		SELECT content, summary, options, evidence, event_data,
		       answer_text, withdrawn_reason, deleted_reason, content_key_id
		FROM messages WHERE id = $1
	`, msgID).Scan(
		&content, &summary, &options, &evidence, &eventData,
		&answerText, &withdrawnReason, &deletedReason, &keyID,
	); err != nil {
		t.Fatalf("inspect raw message %d: %v", msgID, err)
	}
	if keyID == nil || *keyID == "" {
		t.Fatalf("message %d has NULL content_key_id, expected encrypted row", msgID)
	}
	cols := map[string]string{
		"content":          content,
		"summary":          ptrString(summary),
		"options":          string(options),
		"evidence":         string(evidence),
		"event_data":       string(eventData),
		"answer_text":      ptrString(answerText),
		"withdrawn_reason": ptrString(withdrawnReason),
		"deleted_reason":   ptrString(deletedReason),
	}
	for col, val := range cols {
		for _, needle := range needles {
			if needle != "" && strings.Contains(val, needle) {
				t.Fatalf("message %d column %s leaked plaintext %q: %s", msgID, col, needle, val)
			}
		}
	}
}

func ptrString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestMessagesEncryptionEndToEndOnOffMixedAndRotation(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	fixture := seedMsgEncFixture(t, ctx, pool)
	ringV1 := mustRing(t, "v1", 0x11, nil)
	ringV2 := mustRing(t, "v2", 0x22, map[string]byte{"v1": 0x11})
	wrongRing := mustRing(t, "v9", 0x99, nil)

	msgOff := postgres.NewMessagingRepo(pool)
	msgV1 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	msgV2 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	msgWrong := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)

	uiV2 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	uiWrong := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	contentV2 := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	orchV2 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	orchWrong := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	recallV2 := postgres.NewMemoryRecallRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	recallWrong := postgres.NewMemoryRecallRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)

	plainMsg, err := msgOff.CreateMessage(ctx, domain.Message{
		ThreadID:    fixture.threadID,
		OwnerUserID: &fixture.userID,
		Kind:        domain.MessageKindMessage,
		AuthorAgent: &fixture.humanID,
		Content:     "Legacy plain narwhal note",
		Summary:     "Plain narwhal summary",
		CreatedAt:   fixture.now,
	})
	if err != nil {
		t.Fatalf("CreateMessage(off): %v", err)
	}

	encV1Msg, err := msgV1.CreateMessage(ctx, domain.Message{
		ThreadID:    fixture.threadID,
		OwnerUserID: &fixture.userID,
		Kind:        domain.MessageKindMessage,
		AuthorAgent: &fixture.humanID,
		Content:     "Encrypted narwhal sentence under v1",
		Summary:     "Confidential v1 summary",
		CreatedAt:   fixture.now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateMessage(v1): %v", err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, encV1Msg.ID, "narwhal", "Confidential v1")

	optsJSON, _ := json.Marshal([]string{"Use encrypted storage", "Keep legacy plain"})
	recZero := 0
	cardMsg, err := msgV2.CreateMessage(ctx, domain.Message{
		ThreadID:      fixture.threadID,
		OwnerUserID:   &fixture.userID,
		Kind:          domain.MessageKindRequest,
		AuthorAgent:   &fixture.agentID,
		AuthorSession: &fixture.sessID,
		Content:       "Should narwhal messages be encrypted?",
		Summary:       "Encryption decision card",
		Options:       optsJSON,
		Recommended:   &recZero,
		CreatedAt:     fixture.now.Add(2 * time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateMessage(card v2): %v", err)
	}
	if _, err := msgV2.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: cardMsg.ID, AgentID: fixture.humanID}); err != nil {
		t.Fatalf("CreateRequestStatus: %v", err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, cardMsg.ID, "narwhal", "Use encrypted storage", "Encryption decision")

	forYou, err := uiV2.GetForYou(ctx, fixture.userID, false, fixture.now.Add(3*time.Minute))
	if err != nil || len(forYou.PendingRequests) != 1 || forYou.PendingRequests[0].Content != "Should narwhal messages be encrypted?" {
		t.Fatalf("GetForYou = (%+v, %v)", forYou.PendingRequests, err)
	}
	if !strings.Contains(string(forYou.PendingRequests[0].Options), "Use encrypted storage") {
		t.Fatalf("GetForYou options not decrypted: %s", forYou.PendingRequests[0].Options)
	}

	openCards, err := uiV2.ListForYouOpenThreadCards(ctx, fixture.userID)
	if err != nil || len(openCards.Excerpts) < 3 {
		t.Fatalf("ListForYouOpenThreadCards excerpts = (%+v, %v)", openCards.Excerpts, err)
	}
	last3, err := uiV2.ListOverviewThreadLast3(ctx, []int64{fixture.threadID})
	if err != nil || len(last3) != 3 || last3[0].Summary != "Encryption decision card" {
		t.Fatalf("ListOverviewThreadLast3 = (%+v, %v)", last3, err)
	}
	recalled, err := recallV2.LatestMessages(ctx, fixture.userID, fixture.threadID, 0, 10)
	if err != nil || len(recalled) != 3 || recalled[1].Content != "Encrypted narwhal sentence under v1" {
		t.Fatalf("LatestMessages = (%+v, %v)", recalled, err)
	}

	delivered, err := orchV2.FetchUndeliveredItems(ctx, domain.DeliverySessionState{
		AgentID:     fixture.agentID,
		SessionID:   fixture.sessID,
		OwnerUserID: fixture.userID,
		MachineID:   fixture.machID,
	}, 0, 0, 20)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems: %v", err)
	}
	foundV1 := false
	for _, item := range delivered {
		if item.MessageID == encV1Msg.ID && item.Content == "Encrypted narwhal sentence under v1" {
			foundV1 = true
		}
	}
	if !foundV1 {
		t.Fatalf("FetchUndeliveredItems did not return decrypted v1 message: %+v", delivered)
	}

	ansText := "Proceed with amethyst cipher"
	outcome, err := uiV2.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:         cardMsg.ID,
		ThreadID:          fixture.threadID,
		ThreadOwnerUserID: &fixture.userID,
		HumanAgentID:      fixture.humanID,
		UserID:            fixture.userID,
		OptionsJSON:       []byte(`[0]`),
		AnswerText:        &ansText,
		MessageContent:    "Answer: Use encrypted storage — Proceed with amethyst cipher",
		ResultSummary:     "answered",
		Now:               fixture.now.Add(4 * time.Minute),
	})
	if err != nil || outcome.AlreadyResolved || outcome.NotRecipient || outcome.ReplyMessageID <= 0 {
		t.Fatalf("AnswerUIQuestionTx = (%+v, %v)", outcome, err)
	}
	replyID := outcome.ReplyMessageID
	assertNoPlaintextInMessageRow(t, ctx, pool, cardMsg.ID, "amethyst", "Use encrypted storage")
	assertNoPlaintextInMessageRow(t, ctx, pool, replyID, "amethyst")

	searchRepo := postgres.NewMemorySearchRepo(pool, ringV2)
	hits, err := searchRepo.FindMatches(ctx, memoryports.SearchScope{ThreadIDs: []int64{fixture.threadID}, AgentID: fixture.agentID},
		mustQuery(t, domain.MemorySearchInput{Text: "narwhal", Scope: "messages", Limit: 10}))
	if err != nil || len(hits) != 3 {
		t.Fatalf("FindMatches(narwhal) = %d (%+v), err = %v, want 3", len(hits), hits, err)
	}
	decRepo := postgres.NewMemoryDecisionsRepo(pool, ringV2)
	decHits, err := decRepo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID:  fixture.userID,
		ViewerAgentID: fixture.agentID,
		Terms:         mustQuery(t, domain.MemorySearchInput{Text: "amethyst"}).Terms,
		Limit:         10,
	})
	if err != nil || len(decHits) != 1 || decHits[0].Card == nil || decHits[0].Card.AnswerText != ansText {
		t.Fatalf("ListDecisionRecords(amethyst) = (%+v, %v)", decHits, err)
	}

	histRows, err := uiV2.ListForYouHistoryRows(ctx, fixture.userID, []int64{cardMsg.ID}, fixture.now.Add(5*time.Minute))
	if err != nil || len(histRows) != 1 || histRows[0].AnswerText != ansText {
		t.Fatalf("ListForYouHistoryRows = (%+v, %v)", histRows, err)
	}

	deckEvt := json.RawMessage(`{"deck":true,"document_id":` + jsonNumber(fixture.deckID) + `,"files":1,"title":"Secret deck blueprint"}`)
	deckMsgID, err := contentV2.AppendThreadSystemMessage(ctx, domain.ThreadSummary{
		ID: fixture.threadID, OwnerUserID: &fixture.userID,
	}, &fixture.agentID, nil, "worker added 1 file to Secret deck blueprint", string(domain.MessageEventDocument), deckEvt, fixture.now.Add(6*time.Minute))
	if err != nil {
		t.Fatalf("AppendThreadSystemMessage(deck): %v", err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, deckMsgID, "Secret deck blueprint")
	lockedID, lockedEvt, _, found, err := contentV2.LockLastDeckFileMessage(ctx, fixture.threadID, fixture.agentID, fixture.deckID)
	if err != nil || !found || lockedID != deckMsgID || !strings.Contains(string(lockedEvt), "Secret deck blueprint") {
		t.Fatalf("LockLastDeckFileMessage = (%d, %s, found=%v, err=%v)", lockedID, lockedEvt, found, err)
	}

	card2, err := msgV2.CreateMessage(ctx, domain.Message{
		ThreadID:    fixture.threadID,
		OwnerUserID: &fixture.userID,
		Kind:        domain.MessageKindRequest,
		AuthorAgent: &fixture.agentID,
		Content:     "Second card to withdraw",
		CreatedAt:   fixture.now.Add(7 * time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateMessage(card2): %v", err)
	}
	withdrawn, err := msgV2.WithdrawRequest(ctx, card2.ID, fixture.agentID, "Superseded by sapphire plan", fixture.now.Add(8*time.Minute))
	if err != nil || withdrawn.WithdrawnReason != "Superseded by sapphire plan" {
		t.Fatalf("WithdrawRequest = (%q, %v)", withdrawn.WithdrawnReason, err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, card2.ID, "sapphire")

	erased, err := uiV2.EraseMessageTx(ctx, uiports.EraseMessageParams{
		ThreadID:  fixture.threadID,
		MessageID: encV1Msg.ID,
		Signer:    "enc_alice",
		Reason:    "Topaz privacy erasure",
		Now:       fixture.now.Add(9 * time.Minute),
	})
	if err != nil || erased.DeletedReason == nil || *erased.DeletedReason != "Topaz privacy erasure" {
		t.Fatalf("EraseMessageTx = (%+v, %v)", erased, err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, encV1Msg.ID, "Topaz", "narwhal")
	var marksAfterErase []int64
	if err := pool.QueryRow(ctx, `SELECT search_marks FROM messages WHERE id = $1`, encV1Msg.ID).Scan(&marksAfterErase); err != nil || marksAfterErase != nil {
		t.Fatalf("erased message search_marks = (%v, %v), want nil", marksAfterErase, err)
	}
	hitsAfterErase, err := searchRepo.FindMatches(ctx, memoryports.SearchScope{ThreadIDs: []int64{fixture.threadID}, AgentID: fixture.agentID},
		mustQuery(t, domain.MemorySearchInput{Text: "narwhal", Scope: "messages", Limit: 10}))
	if err != nil || len(hitsAfterErase) != 2 {
		t.Fatalf("FindMatches after erase = %d, err = %v, want 2 (plain + card)", len(hitsAfterErase), err)
	}

	if _, err := msgWrong.GetMessage(ctx, cardMsg.ID); err == nil {
		t.Fatal("GetMessage with wrong key must return error")
	}
	if _, _, err := msgWrong.ListMessages(ctx, domain.MessageFilter{ThreadID: fixture.threadID, Limit: 20}); err == nil {
		t.Fatal("ListMessages with wrong key must return error")
	}
	if _, err := msgWrong.ListMessageExtrasRaw(ctx, []int64{cardMsg.ID}); err == nil {
		t.Fatal("ListMessageExtrasRaw with wrong key must return error")
	}
	if _, err := recallWrong.LatestMessages(ctx, fixture.userID, fixture.threadID, 0, 10); err == nil {
		t.Fatal("LatestMessages with wrong key must return error")
	}
	if _, err := uiWrong.ListOverviewThreadLast3(ctx, []int64{fixture.threadID}); err == nil {
		t.Fatal("ListOverviewThreadLast3 with wrong key must return error")
	}
	if _, err := orchWrong.FetchUndeliveredItems(ctx, domain.DeliverySessionState{
		AgentID: fixture.agentID, SessionID: fixture.sessID, OwnerUserID: fixture.userID, MachineID: fixture.machID,
	}, 0, 0, 20); err == nil {
		t.Fatal("FetchUndeliveredItems with wrong key must return error")
	}
	_ = plainMsg
}

func jsonNumber(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestMessagesEncryptionEachModeQuestion(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	fixture := seedMsgEncFixture(t, ctx, pool)
	userTwo := pgSeedOne(t, ctx, pool, `INSERT INTO users (login, display_name, email, state) VALUES ('enc_bob', 'Bob', 'enc-bob@example.test', 'active') RETURNING id`)
	machTwo := pgSeedOne(t, ctx, pool, `INSERT INTO machines (owner_user_id, name, kind, created_at) VALUES ($1, 'enc-box-two', 'machine', $2) RETURNING id`, userTwo, fixture.now)
	humanTwo := pgSeedOne(t, ctx, pool, `INSERT INTO agents (machine_id, agent_type, name, repo, user_id, created_at, last_seen_at) VALUES ($1, 'human', 'enc_bob', 'aucun', $2, $3, $3) RETURNING id`, machTwo, userTwo, fixture.now)
	pgExec(t, ctx, pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from) VALUES ($1, $2, NULL, 'member', $3, 0)`,
		fixture.threadID, humanTwo, fixture.now)

	ring := mustRing(t, "v1", 0x55, nil)
	msgEnc := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)
	uiEnc := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ring)

	optsJSON, _ := json.Marshal([]string{"Ship now", "Wait"})
	eachCard, err := msgEnc.CreateMessage(ctx, domain.Message{
		ThreadID:    fixture.threadID,
		OwnerUserID: &fixture.userID,
		Kind:        domain.MessageKindRequest,
		AuthorAgent: &fixture.agentID,
		Content:     "Encrypted each-mode question?",
		Options:     optsJSON,
		AnswerMode:  apiv3.QuestionAnswerModeEach,
		CreatedAt:   fixture.now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateMessage(each): %v", err)
	}
	if _, err := msgEnc.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: eachCard.ID, AgentID: fixture.humanID}); err != nil {
		t.Fatalf("CreateRequestStatus(human1): %v", err)
	}
	if _, err := msgEnc.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: eachCard.ID, AgentID: humanTwo}); err != nil {
		t.Fatalf("CreateRequestStatus(human2): %v", err)
	}

	ansOne := "Emerald approval from Alice"
	outcome, err := uiEnc.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:         eachCard.ID,
		ThreadID:          fixture.threadID,
		ThreadOwnerUserID: &fixture.userID,
		HumanAgentID:      fixture.humanID,
		UserID:            fixture.userID,
		OptionsJSON:       []byte(`[0]`),
		AnswerText:        &ansOne,
		MessageContent:    "Answer: Ship now — Emerald approval from Alice",
		ResultSummary:     "answered",
		Now:               fixture.now.Add(2 * time.Minute),
	})
	if err != nil || outcome.Settled {
		t.Fatalf("AnswerUIQuestionTx(each 1/2) = (%+v, %v)", outcome, err)
	}

	histRows, err := uiEnc.ListForYouHistoryRows(ctx, fixture.userID, []int64{eachCard.ID}, fixture.now.Add(3*time.Minute))
	if err != nil || len(histRows) != 1 || histRows[0].AnswerText != ansOne {
		t.Fatalf("ListForYouHistoryRows(each) = (%+v, %v)", histRows, err)
	}

	unblocked, err := msgEnc.UnblockQuestionsOnParticipantLeave(ctx, fixture.threadID, humanTwo, &userTwo, fixture.now.Add(4*time.Minute))
	if err != nil || len(unblocked) != 1 || !unblocked[0].Settled {
		t.Fatalf("UnblockQuestionsOnParticipantLeave = (%+v, %v)", unblocked, err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, eachCard.ID, "Emerald", "Ship now")

	states, err := msgEnc.ListQuestionAnswerStates(ctx, []int64{eachCard.ID}, true)
	if err != nil || states[eachCard.ID] == nil || !states[eachCard.ID].Settled {
		t.Fatalf("ListQuestionAnswerStates = (%+v, %v)", states, err)
	}

	closeCard, err := msgEnc.CreateMessage(ctx, domain.Message{
		ThreadID:    fixture.threadID,
		OwnerUserID: &fixture.userID,
		Kind:        domain.MessageKindRequest,
		AuthorAgent: &fixture.agentID,
		Content:     "Encrypted each-mode question to close?",
		AnswerMode:  apiv3.QuestionAnswerModeEach,
		CreatedAt:   fixture.now.Add(5 * time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateMessage(close): %v", err)
	}
	if _, err := msgEnc.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: closeCard.ID, AgentID: fixture.humanID}); err != nil {
		t.Fatalf("CreateRequestStatus(close): %v", err)
	}
	closeRes, err := uiEnc.CloseUIQuestionTx(ctx, uiports.CloseUIQuestionTxParams{
		RequestID:         closeCard.ID,
		ThreadID:          fixture.threadID,
		ThreadOwnerUserID: &fixture.userID,
		HumanAgentID:      fixture.humanID,
		Reason:            "Obsidian decline reason",
		SystemContent:     "Question closed",
		Now:               fixture.now.Add(6 * time.Minute),
	})
	if err != nil || !closeRes.Withdrawn {
		t.Fatalf("CloseUIQuestionTx(each) = (%+v, %v)", closeRes, err)
	}
	assertNoPlaintextInMessageRow(t, ctx, pool, closeCard.ID, "Obsidian")
}
