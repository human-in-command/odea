package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	messagingports "odea/server/internal/ports/messaging"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestThreadSatellitesEncryptionRoundTripRotationAndRawLeakCheck(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 29, 3, 30, 0, 0, time.UTC)

	keyV1 := strings.Repeat("2a", 32)
	keyV2 := strings.Repeat("3b", 32)
	wrongKey := strings.Repeat("4c", 32)
	ringV1, err := domain.NewSecretKeyRingFromHex("v1", keyV1)
	if err != nil {
		t.Fatalf("ringV1: %v", err)
	}
	ringV2, err := domain.NewSecretKeyRingFromHex("v2", keyV2)
	if err != nil {
		t.Fatalf("ringV2: %v", err)
	}
	if err := ringV2.AddFormerKeys("v1:" + keyV1); err != nil {
		t.Fatalf("AddFormerKeys: %v", err)
	}
	wrongRing, err := domain.NewSecretKeyRingFromHex("v3", wrongKey)
	if err != nil {
		t.Fatalf("wrongRing: %v", err)
	}

	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ('sat-enc-u', 'Sat User', 'sat-enc@example.test', 'active') RETURNING id
	`)
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'sat-box', 'machine', $2) RETURNING id
	`, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'sat-worker', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, machID, now)
	humanAgentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, user_id, created_at, last_seen_at)
		VALUES ($1, 'sat-human', 'human', 'odea', $2, $3, $3) RETURNING id
	`, machID, userID, now)
	sessionID := pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'sat01', 'Sat Dev', 'codex', 'push', $2, $2) RETURNING id
	`, agentID, now)

	msgOff := postgres.NewMessagingRepo(pool)
	msgV1 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	msgV2 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	msgWrong := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	uiV1 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	uiV2 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	uiWrong := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	orchV1 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	orchV2 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	sessV2 := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	workerV1 := postgres.NewWorkerRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	workerV2 := postgres.NewWorkerRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)

	thread, err := msgV1.CreateThread(ctx, domain.Thread{
		Subject:        "SatelliteEncThread",
		CreatedBy:      agentID,
		CreatedSession: &sessionID,
		CreatedAt:      now,
		Scope:          domain.ThreadScopePersonal,
		OwnerUserID:    &userID,
		Access:         domain.ThreadAccessFree,
	})
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4), ($1, $5, NULL, 'member', $4)
	`, thread.ID, agentID, sessionID, now, humanAgentID); err != nil {
		t.Fatalf("insert participants: %v", err)
	}

	const (
		plainDecMarker = "PlainDecisionAlphaMarker"
		encDecMarker   = "EncryptedDecisionZirconMarker"
		mandateDecMark = "MandateDecisionQuartzMarker"
		mandateLineMrk = "MandateTransferOnyxMarker"
		rsResultMarker = "ReqStatusResultBerylMarker"
		rsAnswerMarker = "ReqStatusAnswerTopazMarker"
		rsEachAnsMark  = "ReqStatusEachAnswerOpalMarker"
		bcThreadMarker = "BreadcrumbThreadJadeMarker"
		bcOwnerMarker  = "BreadcrumbOwnerRubyMarker"
		pinNoteMarker  = "ThreadPinNoteAmberMarker"
		wkBodyMarker   = "WakeupBodyCoralMarker"
		wkEndMarker    = "WakeupEndReasonPearlMarker"
		wkStopBodyMrk  = "WakeupStopBodyGarnetMarker"
		wkStopEndMrk   = "WakeupStopEndSapphireMarker"
	)

	if _, err := msgOff.CreateDecision(ctx, domain.Decision{
		ThreadID:    thread.ID,
		Kind:        string(domain.DecisionKindDecision),
		Text:        plainDecMarker,
		AuthorAgent: &agentID,
		SessionID:   &sessionID,
		CreatedAt:   now,
	}); err != nil {
		t.Fatalf("plain CreateDecision: %v", err)
	}
	encDecID, err := msgV1.InsertDecisionRecord(ctx, messagingports.CreateDecisionRecordParams{
		ThreadID:    thread.ID,
		Text:        encDecMarker,
		AuthorAgent: agentID,
		SessionID:   &sessionID,
		CreatedAt:   now.Add(time.Second),
	})
	if err != nil {
		t.Fatalf("InsertDecisionRecord: %v", err)
	}
	if _, err := msgV1.TakeThreadMandateTx(ctx, messagingports.TakeThreadMandateTxParams{
		ThreadID:       thread.ID,
		ActorAgentID:   agentID,
		ActorSessionID: sessionID,
		SpokeAt:        now,
		Line:           mandateLineMrk,
		SysText:        "Mandate taken",
		DecisionText:   mandateDecMark,
		Now:            now.Add(2 * time.Second),
	}, func(messagingports.ThreadMandateLockRow) error { return nil }); err != nil {
		t.Fatalf("TakeThreadMandateTx: %v", err)
	}

	decRows, err := msgV2.ListThreadDecisionRows(ctx, thread.ID, 0, 20)
	if err != nil || len(decRows) != 3 {
		t.Fatalf("ListThreadDecisionRows = (%+v, %v)", decRows, err)
	}
	if decRows[0].Text != plainDecMarker || decRows[1].Text != encDecMarker || decRows[2].Text != mandateDecMark {
		t.Fatalf("unexpected decision texts: %+v", decRows)
	}
	if _, err := msgWrong.ListThreadDecisionRows(ctx, thread.ID, 0, 20); err == nil {
		t.Fatal("expected error reading decisions with wrong key")
	}

	memDecRepo := postgres.NewMemoryDecisionsRepo(pool, ringV2)
	foundDec, err := memDecRepo.ListDecisionRecords(ctx, memoryports.DecisionFilter{
		ViewerUserID:  userID,
		ViewerAgentID: agentID,
		ThreadID:      thread.ID,
		Terms:         []domain.MemorySearchTerm{{Words: []string{strings.ToLower(encDecMarker)}}},
		Limit:         10,
	})
	if err != nil || len(foundDec) != 1 || foundDec[0].Register == nil || foundDec[0].Register.ID != encDecID || foundDec[0].Register.Text != encDecMarker {
		t.Fatalf("MemoryDecisionsRepo encrypted search = (%+v, %v)", foundDec, err)
	}

	reqMsgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, answer_mode, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'Choose one', 'each', $5) RETURNING id
	`, thread.ID, userID, agentID, sessionID, now)
	reqStatus, err := msgV1.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: reqMsgID, AgentID: agentID, SessionID: &sessionID})
	if err != nil {
		t.Fatalf("CreateRequestStatus: %v", err)
	}
	resText := rsResultMarker
	doneAt := now.Add(3 * time.Second)
	updatedStatus, err := msgV1.UpdateRequestStatus(ctx, reqStatus.ID, &now, nil, &doneAt, &resText)
	if err != nil || updatedStatus.Result != rsResultMarker {
		t.Fatalf("UpdateRequestStatus = (%+v, %v)", updatedStatus, err)
	}
	if _, err := msgV1.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: reqMsgID, AgentID: humanAgentID}); err != nil {
		t.Fatalf("CreateRequestStatus human: %v", err)
	}
	eachAns := rsEachAnsMark
	ansOutcome, err := uiV1.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:         reqMsgID,
		ThreadID:          thread.ID,
		ThreadOwnerUserID: &userID,
		HumanAgentID:      humanAgentID,
		UserID:            userID,
		AnswerText:        &eachAns,
		MessageContent:    "Answered",
		ResultSummary:     rsAnswerMarker,
		Now:               now.Add(4 * time.Second),
	})
	if err != nil || ansOutcome.AnswerState == nil {
		t.Fatalf("AnswerUIQuestionTx = (%+v, %v)", ansOutcome, err)
	}
	if len(ansOutcome.AnswerState.Answers) != 1 || ansOutcome.AnswerState.Answers[0].Text != rsEachAnsMark {
		t.Fatalf("AnswerUIQuestionTx state = %+v", ansOutcome.AnswerState)
	}

	byMsg, err := msgV2.ListRequestStatusesByMessages(ctx, []int64{reqMsgID})
	if err != nil || len(byMsg[reqMsgID]) != 2 {
		t.Fatalf("ListRequestStatusesByMessages = (%+v, %v)", byMsg, err)
	}
	if byMsg[reqMsgID][0].Result != rsResultMarker || byMsg[reqMsgID][1].Result != rsAnswerMarker || derefOpt(byMsg[reqMsgID][1].AnswerText) != rsEachAnsMark {
		t.Fatalf("unexpected request statuses: %+v", byMsg[reqMsgID])
	}
	humanFact, err := uiV2.GetHumanRecipientForRequest(ctx, userID, reqMsgID)
	if err != nil || humanFact.Result != rsAnswerMarker || humanFact.AnswerText != rsEachAnsMark {
		t.Fatalf("GetHumanRecipientForRequest = (%+v, %v)", humanFact, err)
	}
	histRows, err := uiV2.ListForYouHistoryRows(ctx, userID, []int64{reqMsgID}, now)
	if err != nil || len(histRows) != 1 || histRows[0].AnswerText != rsEachAnsMark {
		t.Fatalf("ListForYouHistoryRows = (%+v, %v)", histRows, err)
	}
	if _, err := msgWrong.ListRequestStatusesByMessages(ctx, []int64{reqMsgID}); err == nil {
		t.Fatal("expected error reading request_statuses with wrong key")
	}

	updatedResV2 := "RotatedResultV2Marker"
	if _, err := msgV2.UpdateRequestStatus(ctx, byMsg[reqMsgID][1].ID, nil, nil, nil, &updatedResV2); err != nil {
		t.Fatalf("v2 UpdateRequestStatus rotation: %v", err)
	}
	rotStatus, err := msgV2.GetRequestStatusForActor(ctx, reqMsgID, humanAgentID, nil)
	if err != nil || rotStatus.Result != updatedResV2 || derefOpt(rotStatus.AnswerText) != rsEachAnsMark {
		t.Fatalf("rotated status = (%+v, %v)", rotStatus, err)
	}

	if _, err := msgV1.InsertSignalBreadcrumb(ctx, agentID, thread.ID, bcThreadMarker, nil, now, &sessionID); err != nil {
		t.Fatalf("InsertSignalBreadcrumb: %v", err)
	}
	if _, err := orchV1.InsertSessionBreadcrumb(ctx, agentID, &sessionID, "signal", bcOwnerMarker, now.Add(time.Second)); err != nil {
		t.Fatalf("InsertSessionBreadcrumb: %v", err)
	}
	uiBCs, err := uiV2.ListBreadcrumbs(ctx, uiports.UIBreadcrumbQuery{ForSession: true, AgentID: agentID, SessionID: sessionID, Limit: 10})
	if err != nil || len(uiBCs) != 2 || uiBCs[0].Line != bcThreadMarker || uiBCs[1].Line != bcOwnerMarker {
		t.Fatalf("ListBreadcrumbs = (%+v, %v)", uiBCs, err)
	}
	if _, err := uiWrong.ListBreadcrumbs(ctx, uiports.UIBreadcrumbQuery{ForSession: true, AgentID: agentID, SessionID: sessionID, Limit: 10}); err == nil {
		t.Fatal("expected error reading breadcrumbs with wrong key")
	}
	delivered, err := orchV2.FetchUndeliveredItems(ctx, domain.DeliverySessionState{SessionID: sessionID, AgentID: agentID, OwnerUserID: userID}, 0, 0, 20)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems: %v", err)
	}
	bcDelivered := 0
	for _, item := range delivered {
		if item.Kind == "breadcrumb" && (item.Content == bcThreadMarker || item.Content == bcOwnerMarker) {
			bcDelivered++
		}
	}
	if bcDelivered != 2 {
		t.Fatalf("expected 2 decrypted delivered breadcrumbs, got %d in %+v", bcDelivered, delivered)
	}
	welcomeBCs, _, err := sessV2.ListAndMarkWelcomeBreadcrumbs(ctx, agentID, sessionID, 10, domain.WakeModePush, now)
	if err != nil || len(welcomeBCs) != 2 || welcomeBCs[0].Line != bcThreadMarker || welcomeBCs[1].Line != bcOwnerMarker {
		t.Fatalf("ListAndMarkWelcomeBreadcrumbs = (%+v, %v)", welcomeBCs, err)
	}

	pinNote := pinNoteMarker
	if _, err := uiV1.SetThreadPinMark(ctx, userID, thread.ID, "waiting", &pinNote, now); err != nil {
		t.Fatalf("SetThreadPinMark: %v", err)
	}
	pins, err := msgV2.ListThreadPinsForUser(ctx, userID, []int64{thread.ID})
	if err != nil || len(pins) != 1 || derefOpt(pins[0].Note) != pinNoteMarker {
		t.Fatalf("ListThreadPinsForUser = (%+v, %v)", pins, err)
	}
	bundle, err := msgV2.LoadThreadListBundle(ctx, messagingports.ThreadListBundleInput{ViewerUserID: userID, ThreadIDs: []int64{thread.ID}})
	if err != nil || len(bundle.Pins) != 1 || derefOpt(bundle.Pins[0].Note) != pinNoteMarker {
		t.Fatalf("LoadThreadListBundle pins = (%+v, %v)", bundle.Pins, err)
	}
	openCards, err := uiV2.ListForYouOpenThreadCards(ctx, userID)
	if err != nil || len(openCards.Threads) != 1 || derefOpt(openCards.Threads[0].PinNote) != pinNoteMarker {
		t.Fatalf("ListForYouOpenThreadCards pin = (%+v, %v)", openCards.Threads, err)
	}

	nextFire := now.Add(5 * time.Minute)
	endsAt := now.Add(time.Hour)
	wk1, err := msgV1.CreateWakeup(ctx, domain.Wakeup{
		ThreadID:    thread.ID,
		Body:        wkBodyMarker,
		FirstFireAt: nextFire,
		EndsAt:      &endsAt,
		NextFireAt:  &nextFire,
		SetByAgent:  agentID,
		SetAt:       now,
	})
	if err != nil || wk1.Body != wkBodyMarker {
		t.Fatalf("CreateWakeup 1 = (%+v, %v)", wk1, err)
	}
	wk2, err := msgV1.CreateWakeup(ctx, domain.Wakeup{
		ThreadID:    thread.ID,
		Body:        wkStopBodyMrk,
		FirstFireAt: nextFire.Add(time.Minute),
		EndsAt:      &endsAt,
		NextFireAt:  &nextFire,
		SetByAgent:  agentID,
		SetAt:       now,
	})
	if err != nil || wk2.Body != wkStopBodyMrk {
		t.Fatalf("CreateWakeup 2 = (%+v, %v)", wk2, err)
	}

	meta, err := uiV2.LoadOverviewThreadMeta(ctx, []int64{thread.ID})
	if err != nil || meta.Wakeups[thread.ID].Body != wkBodyMarker {
		t.Fatalf("LoadOverviewThreadMeta wakeup = (%+v, %v)", meta.Wakeups, err)
	}
	inv, err := orchV2.BuildSessionThreadInventory(ctx, sessionID, agentID, now)
	if err != nil || len(inv) != 1 || len(inv[0].Wakeups) != 2 || inv[0].Wakeups[0].Text != wkBodyMarker {
		t.Fatalf("BuildSessionThreadInventory wakeups = (%+v, %v)", inv, err)
	}
	withdrawn, err := msgV2.WithdrawWakeup(ctx, thread.ID, wk1.Number, wkEndMarker, now.Add(time.Minute))
	if err != nil || withdrawn.Body != wkBodyMarker || withdrawn.EndReason != wkEndMarker {
		t.Fatalf("WithdrawWakeup = (%+v, %v)", withdrawn, err)
	}
	stopped, err := workerV2.StopThreadWakeups(ctx, thread.ID, wkStopEndMrk, now.Add(2*time.Minute))
	if err != nil || len(stopped) != 1 || stopped[0].Body != wkStopBodyMrk {
		t.Fatalf("StopThreadWakeups = (%+v, %v)", stopped, err)
	}
	rawWakeups, err := msgV2.ListThreadWakeupsRaw(ctx, thread.ID)
	if err != nil || len(rawWakeups) != 2 || derefOpt(rawWakeups[0].EndReason) != wkEndMarker || derefOpt(rawWakeups[1].EndReason) != wkStopEndMrk {
		t.Fatalf("ListThreadWakeupsRaw = (%+v, %v)", rawWakeups, err)
	}
	if _, err := workerV1.InsertBreadcrumb(ctx, agentID, &sessionID, nil, "signal", "WorkerOwnerBCMarker", nil, now); err != nil {
		t.Fatalf("WorkerRepo.InsertBreadcrumb: %v", err)
	}

	for table, query := range map[string]string{
		"decisions":         `SELECT COALESCE(string_agg(text, ' '), '') FROM decisions WHERE content_key_id IS NOT NULL`,
		"request_statuses":  `SELECT COALESCE(string_agg(COALESCE(result, '') || ' ' || COALESCE(answer_text, ''), ' '), '') FROM request_statuses WHERE content_key_id IS NOT NULL`,
		"breadcrumbs":       `SELECT COALESCE(string_agg(line, ' '), '') FROM breadcrumbs WHERE content_key_id IS NOT NULL`,
		"thread_pins":       `SELECT COALESCE(string_agg(COALESCE(note, ''), ' '), '') FROM thread_pins WHERE content_key_id IS NOT NULL`,
		"wakeups":           `SELECT COALESCE(string_agg(body || ' ' || COALESCE(end_reason, ''), ' '), '') FROM wakeups WHERE content_key_id IS NOT NULL`,
		"mandate_transfers": `SELECT COALESCE(string_agg(line, ' '), '') FROM mandate_transfers WHERE content_key_id IS NOT NULL`,
	} {
		var raw string
		if err := pool.QueryRow(ctx, query).Scan(&raw); err != nil {
			t.Fatalf("raw leak query %s: %v", table, err)
		}
		if raw == "" {
			t.Fatalf("expected encrypted rows in %s", table)
		}
		for _, marker := range []string{
			encDecMarker, mandateDecMark, mandateLineMrk,
			rsResultMarker, rsAnswerMarker, rsEachAnsMark, updatedResV2,
			bcThreadMarker, bcOwnerMarker, "WorkerOwnerBCMarker",
			pinNoteMarker, wkBodyMarker, wkEndMarker, wkStopBodyMrk, wkStopEndMrk,
		} {
			if strings.Contains(strings.ToLower(raw), strings.ToLower(marker)) {
				t.Fatalf("table %s leaked plaintext marker %q in raw DB: %q", table, marker, raw)
			}
		}
	}
}
