package postgres_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	messagingports "odea/server/internal/ports/messaging"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestOtherContentEncryptionAll19TablesMarkerSweep(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 29, 5, 20, 0, 0, time.UTC)

	const marker = "ZirconMarker1842Sweep"

	keyV1 := strings.Repeat("b1", 32)
	keyV2 := strings.Repeat("c2", 32)
	wrongKey := strings.Repeat("d3", 32)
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
		INSERT INTO users (login, display_name, email, platform_admin, state)
		VALUES ('sweep1842', 'Sweep User', 'sweep1842@example.test', TRUE, 'active') RETURNING id
	`)
	orgID := pgSeedOne(t, ctx, pool, `INSERT INTO organizations (name, state) VALUES ('Sweep Org', 'active') RETURNING id`)
	teamID := pgSeedOne(t, ctx, pool, `INSERT INTO teams (organization_id, name, is_default) VALUES ($1, 'Sweep Team', TRUE) RETURNING id`, orgID)
	if _, err := pool.Exec(ctx, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, teamID, userID); err != nil {
		t.Fatalf("seed team member: %v", err)
	}
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'sweep-box', 'machine', $2) RETURNING id
	`, userID, now)
	instID := pgSeedOne(t, ctx, pool, `
		INSERT INTO installations (machine_id, tool, capabilities)
		VALUES ($1, 'codex', '{}'::jsonb) RETURNING id
	`, machID)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'sweep-worker', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, machID, now)
	inviteAgentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'sweep-invitee', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, machID, now)
	humanAgentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, user_id, created_at, last_seen_at)
		VALUES ($1, 'sweep-human', 'human', 'odea', $2, $3, $3) RETURNING id
	`, machID, userID, now)

	authV1 := postgres.NewAuthRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	authV2 := postgres.NewAuthRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	authWrong := postgres.NewAuthRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	sessV1 := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	sessV2 := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	sessWrong := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	msgV1 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	msgV2 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	contentV1 := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	contentV2 := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	contentWrong := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	orchV1 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	orchV2 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	orchWrong := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	uiV1 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	uiV2 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	uiWrong := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	workerV2 := postgres.NewWorkerRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)

	sess, err := sessV1.CreateSession(ctx, domain.Session{
		AgentID:        agentID,
		Code:           "swp01",
		Role:           "SweepDev",
		Adapter:        "codex",
		WakeMode:       domain.WakeModePush,
		StartedAt:      now,
		InstallationID: &instID,
		TaskContract:   []byte(`{"goal":"` + marker + `_task_v1"}`),
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := sessV2.SetSessionTaskContract(ctx, sess.ID, []byte(`{"goal":"`+marker+`_task_v2"}`)); err != nil {
		t.Fatalf("SetSessionTaskContract: %v", err)
	}
	gotSess, err := sessV2.GetSessionByID(ctx, sess.ID)
	if err != nil || !strings.Contains(string(gotSess.TaskContract), marker+"_task_v2") {
		t.Fatalf("GetSessionByID task_contract = (%s, %v)", gotSess.TaskContract, err)
	}
	if _, err := sessWrong.GetSessionByID(ctx, sess.ID); err == nil {
		t.Fatal("expected wrong key to fail GetSessionByID")
	}

	thread, err := msgV1.CreateThread(ctx, domain.Thread{
		Subject:        marker + "_thread_subject",
		Goal:           marker + "_thread_goal",
		HumanQuote:     marker + "_thread_quote",
		CreatedBy:      agentID,
		CreatedSession: &sess.ID,
		CreatedAt:      now,
		Scope:          domain.ThreadScopeTeam,
		TeamID:         &teamID,
		Access:         domain.ThreadAccessFree,
	})
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4), ($1, $5, NULL, 'member', $4)
	`, thread.ID, agentID, sess.ID, now, humanAgentID); err != nil {
		t.Fatalf("seed thread_participants: %v", err)
	}

	if _, err := msgV1.TakeThreadMandateTx(ctx, messagingports.TakeThreadMandateTxParams{
		ThreadID:       thread.ID,
		ActorAgentID:   agentID,
		ActorSessionID: sess.ID,
		SpokeAt:        now,
		Line:           marker + "_mandate_line",
		SysText:        "Mandate transferred",
		DecisionText:   marker + "_decision_text",
		Now:            now.Add(2 * time.Second),
	}, func(messagingports.ThreadMandateLockRow) error { return nil }); err != nil {
		t.Fatalf("TakeThreadMandateTx: %v", err)
	}

	if _, err := msgV1.InsertSignalBreadcrumb(ctx, agentID, thread.ID, marker+"_breadcrumb_line", &humanAgentID, now, &sess.ID); err != nil {
		t.Fatalf("InsertSignalBreadcrumb: %v", err)
	}

	reqMsgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, answer_mode, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'Request', 'each', $5) RETURNING id
	`, thread.ID, teamID, agentID, sess.ID, now)
	reqStatus, err := msgV1.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: reqMsgID, AgentID: agentID, SessionID: &sess.ID})
	if err != nil {
		t.Fatalf("CreateRequestStatus: %v", err)
	}
	resText := marker + "_rs_result"
	doneAt := now.Add(3 * time.Second)
	if _, err := msgV1.UpdateRequestStatus(ctx, reqStatus.ID, &now, nil, &doneAt, &resText); err != nil {
		t.Fatalf("UpdateRequestStatus: %v", err)
	}
	if _, err := msgV1.CreateRequestStatus(ctx, domain.RequestStatus{MessageID: reqMsgID, AgentID: humanAgentID}); err != nil {
		t.Fatalf("CreateRequestStatus human: %v", err)
	}
	rsAnsText := marker + "_rs_answer_text"
	if _, err := uiV1.AnswerUIQuestionTx(ctx, uiports.AnswerUIQuestionTxParams{
		RequestID:      reqMsgID,
		ThreadID:       thread.ID,
		ThreadTeamID:   &teamID,
		HumanAgentID:   humanAgentID,
		UserID:         userID,
		AnswerText:     &rsAnsText,
		MessageContent: "Answered",
		ResultSummary:  marker + "_rs_answer_summary",
		Now:            now.Add(4 * time.Second),
	}); err != nil {
		t.Fatalf("AnswerUIQuestionTx: %v", err)
	}

	pinNote := marker + "_pin_note"
	if _, err := uiV1.SetThreadPinMark(ctx, userID, thread.ID, "waiting", &pinNote, now); err != nil {
		t.Fatalf("SetThreadPinMark: %v", err)
	}

	sealedStep, stepKey, err := domain.WriteStoredContent(domain.ContentEncryptionOn, ringV1, domain.ThreadContentScope("thread_steps", "body", thread.ID), marker+"_step_body")
	if err != nil {
		t.Fatalf("seal thread_steps: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO thread_steps (thread_id, body, added_by, content_key_id) VALUES ($1, $2, $3, $4)`, thread.ID, sealedStep, agentID, stepKey); err != nil {
		t.Fatalf("seed encrypted thread_step: %v", err)
	}

	endsAt := now.Add(time.Hour)
	wk, err := msgV1.CreateWakeup(ctx, domain.Wakeup{
		ThreadID:    thread.ID,
		Body:        marker + "_wakeup_body",
		FirstFireAt: doneAt,
		EndsAt:      &endsAt,
		NextFireAt:  &doneAt,
		SetByAgent:  agentID,
		SetAt:       now,
	})
	if err != nil {
		t.Fatalf("CreateWakeup: %v", err)
	}
	if _, err := msgV2.WithdrawWakeup(ctx, thread.ID, wk.Number, marker+"_wakeup_end", now.Add(4*time.Second)); err != nil {
		t.Fatalf("WithdrawWakeup: %v", err)
	}

	act, err := orchV1.CreateAction(ctx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: &instID,
		RequesterKind:        domain.RequesterKindOperator,
		RequesterHandle:      "sweep@odea",
		Depth:                1,
		State:                domain.ActionStateRequested,
		Parameters:           []byte(`{"role":"SweepRole","brief":"` + marker + `_action_brief"}`),
		RequestedAt:          now,
	})
	if err != nil {
		t.Fatalf("CreateAction: %v", err)
	}
	if _, err := orchV2.CompleteAction(ctx, act.ID, domain.ActionStateDone, []byte(`{"message":"`+marker+`_action_result"}`), now.Add(time.Minute)); err != nil {
		t.Fatalf("CompleteAction: %v", err)
	}

	handoffDue := now.Add(10 * time.Minute)
	ho, err := orchV1.CreateHandoff(ctx, domain.Handoff{
		SessionID:       sess.ID,
		AgentID:         agentID,
		State:           domain.HandoffStateNote,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: "sweep@odea",
		OwnerUserID:     &userID,
		Parameters:      []byte(`{"role":"SweepDev","brief":"` + marker + `_handoff_brief"}`),
		Reason:          marker + "_handoff_reason",
		RequestedAt:     now,
		DueAt:           &handoffDue,
		TriggerKind:     "manual",
	})
	if err != nil {
		t.Fatalf("CreateHandoff: %v", err)
	}
	if _, err := orchV2.UpdateHandoffNoteAndLaunch(ctx, ho.ID, marker+"_handoff_note", act.ID, now.Add(time.Minute)); err != nil {
		t.Fatalf("UpdateHandoffNoteAndLaunch: %v", err)
	}

	fb, err := authV1.CreateAgentFeedback(ctx, authports.CreateAgentFeedbackParams{
		OwnerUserID: &userID,
		SessionID:   &sess.ID,
		ActorHandle: "sweep-worker@sweep-box",
		Category:    "bug",
		Title:       marker + "_fb_title",
		Detail:      marker + "_fb_detail",
		Command:     "odea write",
		ThreadID:    &thread.ID,
	})
	if err != nil || fb.Title != marker+"_fb_title" || fb.Detail != marker+"_fb_detail" {
		t.Fatalf("CreateAgentFeedback = (%+v, %v)", fb, err)
	}
	triagedStatus := "triaged"
	triageNote := marker + "_fb_triage"
	fbUpdated, err := authV2.UpdateAgentFeedback(ctx, fb.ID, &triagedStatus, &triageNote)
	if err != nil || fbUpdated.Title != marker+"_fb_title" || fbUpdated.TriageNote != triageNote {
		t.Fatalf("UpdateAgentFeedback = (%+v, %v)", fbUpdated, err)
	}
	fbList, err := authV2.ListAgentFeedback(ctx, "triaged", 10)
	if err != nil || len(fbList) != 1 || fbList[0].TriageNote != triageNote {
		t.Fatalf("ListAgentFeedback = (%+v, %v)", fbList, err)
	}
	fbTele, err := authV2.GetFeedbackTelemetry(ctx, 10)
	if err != nil || len(fbTele.Recent) != 1 || fbTele.Recent[0].Detail != marker+"_fb_detail" {
		t.Fatalf("GetFeedbackTelemetry = (%+v, %v)", fbTele, err)
	}
	if _, err := authWrong.ListAgentFeedback(ctx, "", 10); err == nil {
		t.Fatal("expected wrong key to fail ListAgentFeedback")
	}

	joinSess, err := sessV1.CreateSession(ctx, domain.Session{
		AgentID:   inviteAgentID,
		Code:      "swp02",
		Role:      "Joiner",
		Adapter:   "codex",
		WakeMode:  domain.WakeModePush,
		StartedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateSession joiner: %v", err)
	}
	erOpenID, err := msgV1.CreateEntryRequest(ctx, thread.ID, inviteAgentID, joinSess.ID, marker+"_er_open_reason", now)
	if err != nil {
		t.Fatalf("CreateEntryRequest open: %v", err)
	}
	erRejID, err := msgV1.CreateEntryRequest(ctx, thread.ID, inviteAgentID, joinSess.ID, marker+"_er_rej_reason", now.Add(time.Second))
	if err != nil {
		t.Fatalf("CreateEntryRequest rejected: %v", err)
	}
	decNote := marker + "_er_decision_note"
	rejected, err := msgV2.RejectPendingEntryRequest(ctx, erRejID, &userID, &decNote)
	if err != nil || !rejected {
		t.Fatalf("RejectPendingEntryRequest = (%v, %v)", rejected, err)
	}

	gwProp, err := contentV1.CreateGatewayProposal(ctx, domain.GatewayProposal{
		ThreadID:        thread.ID,
		Action:          "create",
		Name:            "sweep-gw",
		DurationHours:   24,
		IncludeHistory:  true,
		Permissions:     "read_write",
		RequesterHandle: "sweep-worker@sweep-box",
	}, now)
	if err != nil {
		t.Fatalf("CreateGatewayProposal: %v", err)
	}
	if err := contentV2.DecideGatewayProposal(ctx, gwProp.ID, "rejected", marker+"_gw_reason", nil, &userID, now.Add(5*time.Second)); err != nil {
		t.Fatalf("DecideGatewayProposal: %v", err)
	}
	gotGW, err := contentV2.GetGatewayProposal(ctx, gwProp.ID)
	if err != nil || gotGW.Reason != marker+"_gw_reason" {
		t.Fatalf("GetGatewayProposal = (%+v, %v)", gotGW, err)
	}
	if _, err := contentWrong.GetGatewayProposal(ctx, gwProp.ID); err == nil {
		t.Fatal("expected wrong key to fail GetGatewayProposal")
	}

	invOpen, created, err := msgV1.CreateOrReusePendingAgentInvite(ctx, domain.PendingAgentInvite{
		ThreadID:        thread.ID,
		TeamID:          teamID,
		TargetAgentID:   inviteAgentID,
		TargetSessionID: &joinSess.ID,
		OwnerUserID:     userID,
		RequesterHandle: "sweep-worker@sweep-box",
		Reason:          marker + "_invite_reason",
		CreatedAt:       now,
	})
	if err != nil || !created || invOpen.Reason != marker+"_invite_reason" {
		t.Fatalf("CreateOrReusePendingAgentInvite = (%+v, %v, %v)", invOpen, created, err)
	}
	invHistAgentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'sweep-invitee-hist', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, machID, now)
	invDec, createdHist, err := msgV1.CreateOrReusePendingAgentInvite(ctx, domain.PendingAgentInvite{
		ThreadID:        thread.ID,
		TeamID:          teamID,
		TargetAgentID:   invHistAgentID,
		OwnerUserID:     userID,
		RequesterHandle: "sweep-worker@sweep-box",
		Reason:          marker + "_invite_hist_reason",
		CreatedAt:       now,
	})
	if err != nil || !createdHist || invDec.Reason != marker+"_invite_hist_reason" {
		t.Fatalf("CreateOrReusePendingAgentInvite hist = (%+v, %v, %v)", invDec, createdHist, err)
	}
	if okDec, err := msgV2.DecidePendingAgentInvite(ctx, invDec.ID, "refused", userID, now.Add(6*time.Second)); err != nil || !okDec {
		t.Fatalf("DecidePendingAgentInvite = (%v, %v)", okDec, err)
	}
	if _, err := msgV2.CloseThread(ctx, thread.ID, agentID, "voluntary", marker+"_thread_conclusion", now.Add(7*time.Second)); err != nil {
		t.Fatalf("CloseThread: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE threads SET state = 'open', closed_at = NULL WHERE id = $1`, thread.ID); err != nil {
		t.Fatalf("reopen thread for sweep reads: %v", err)
	}

	permOpen, err := orchV1.UpsertPermissionRequest(ctx, domain.PermissionRequest{
		RequestID:   "perm-open-1842",
		MachineID:   machID,
		SessionID:   sess.ID,
		Kind:        "tool",
		Tool:        "Bash",
		Input:       []byte(`{"cmd":"` + marker + `_perm_input"}`),
		InputSHA256: "sha-open",
		Options:     []byte(`["allow","` + marker + `_perm_opt"]`),
		Since:       now,
		ExpiresOn:   now.Add(time.Hour),
		UpdatedAt:   now,
	})
	if err != nil || !strings.Contains(string(permOpen.Input), marker+"_perm_input") {
		t.Fatalf("UpsertPermissionRequest open = (%+v, %v)", permOpen, err)
	}
	if _, err := orchWrong.GetPermissionRequest(ctx, permOpen.RequestID); err == nil {
		t.Fatal("expected wrong key to fail GetPermissionRequest")
	}
	permDec, err := orchV1.UpsertPermissionRequest(ctx, domain.PermissionRequest{
		RequestID:   "perm-dec-1842",
		MachineID:   machID,
		SessionID:   sess.ID,
		Kind:        "tool",
		Tool:        "Bash",
		Input:       []byte(`{"cmd":"` + marker + `_perm_dec_input"}`),
		InputSHA256: "sha-dec",
		Options:     []byte(`["allow","` + marker + `_perm_dec_opt"]`),
		Since:       now,
		ExpiresOn:   now.Add(time.Hour),
		UpdatedAt:   now,
	})
	if err != nil {
		t.Fatalf("UpsertPermissionRequest dec: %v", err)
	}
	decidedPerm, err := orchV2.DecidePermissionRequest(ctx, permDec.RequestID, "denied", "deny", marker+"_perm_reason", "sweep@odea", now.Add(10*time.Second))
	if err != nil || decidedPerm.Reason != marker+"_perm_reason" || !strings.Contains(string(decidedPerm.Options), marker+"_perm_dec_opt") {
		t.Fatalf("DecidePermissionRequest = (%+v, %v)", decidedPerm, err)
	}
	permExp, err := orchV1.UpsertPermissionRequest(ctx, domain.PermissionRequest{
		RequestID:   "perm-exp-1842",
		MachineID:   machID,
		SessionID:   sess.ID,
		Kind:        "tool",
		Tool:        "Bash",
		Input:       []byte(`{"cmd":"` + marker + `_perm_exp_input"}`),
		InputSHA256: "sha-exp",
		Options:     []byte(`["allow","` + marker + `_perm_exp_opt"]`),
		Since:       now.Add(-2 * time.Hour),
		ExpiresOn:   now.Add(-time.Hour),
		UpdatedAt:   now.Add(-2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("UpsertPermissionRequest exp: %v", err)
	}
	swept, err := workerV2.SweepPermissionRequests(ctx, now)
	if err != nil || len(swept) != 1 || swept[0].RequestID != permExp.RequestID {
		t.Fatalf("SweepPermissionRequests = (%+v, %v)", swept, err)
	}

	sections, err := uiV2.ListForYouSections(ctx, userID, now.Add(-time.Hour), now)
	if err != nil {
		t.Fatalf("ListForYouSections: %v", err)
	}
	if len(sections.PendingInvites) != 1 || sections.PendingInvites[0].Reason != marker+"_invite_reason" {
		t.Fatalf("ForYou PendingInvites = %+v", sections.PendingInvites)
	}
	if len(sections.JoinRequests) != 1 || sections.JoinRequests[0].ID != erOpenID || sections.JoinRequests[0].Reason != marker+"_er_open_reason" {
		t.Fatalf("ForYou JoinRequests = %+v", sections.JoinRequests)
	}
	if len(sections.OpenPermissions) != 1 || !strings.Contains(string(sections.OpenPermissions[0].InputRaw), marker+"_perm_input") || !strings.Contains(string(sections.OpenPermissions[0].OptionsRaw), marker+"_perm_opt") {
		t.Fatalf("ForYou OpenPermissions = %+v", sections.OpenPermissions)
	}
	threadPerms, err := uiV2.ListOpenThreadPermissions(ctx, thread.ID, userID, now)
	if err != nil || len(threadPerms) != 1 || !strings.Contains(string(threadPerms[0].InputRaw), marker+"_perm_input") {
		t.Fatalf("ListOpenThreadPermissions = (%+v, %v)", threadPerms, err)
	}
	if _, err := uiWrong.ListForYouSections(ctx, userID, now.Add(-time.Hour), now); err == nil {
		t.Fatal("expected wrong key to fail ListForYouSections")
	}
	hist, err := uiV2.ListForYouHistoryEntries(ctx, userID, 50, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("ListForYouHistoryEntries: %v", err)
	}
	var sawHistJoin, sawHistGW, sawHistPerm, sawHistInvite bool
	for _, entry := range hist {
		if entry.Kind == apiv3.ForYouHistoryKindJoinRequest && entry.ID == erRejID && entry.Summary == marker+"_er_rej_reason" && entry.Detail == decNote {
			sawHistJoin = true
		}
		if entry.Kind == apiv3.ForYouHistoryKindGatewayProposal && entry.ID == gwProp.ID && entry.Summary == marker+"_gw_reason" {
			sawHistGW = true
		}
		if entry.Kind == apiv3.ForYouHistoryKindPermission && entry.ID == permDec.ID && entry.Summary == marker+"_perm_reason" {
			sawHistPerm = true
		}
		if entry.Kind == apiv3.ForYouHistoryKindAgentInvite && entry.ID == invDec.ID && entry.Summary == marker+"_invite_hist_reason" {
			sawHistInvite = true
		}
	}
	if !sawHistJoin || !sawHistGW || !sawHistPerm || !sawHistInvite {
		t.Fatalf("ForYou history decryption incomplete (join=%v gw=%v perm=%v inv=%v): %+v", sawHistJoin, sawHistGW, sawHistPerm, sawHistInvite, hist)
	}

	preset, err := uiV1.CreateUIPreset(ctx, userID, marker+"_preset_title_v1", marker+"_preset_body_v1", domain.PresetPlaceThread, now)
	if err != nil {
		t.Fatalf("CreateUIPreset: %v", err)
	}
	if err := uiV2.UpdateUIPreset(ctx, preset.ID, userID, marker+"_preset_title_v2", marker+"_preset_body_v2", domain.PresetPlaceBoth, now.Add(time.Minute)); err != nil {
		t.Fatalf("UpdateUIPreset: %v", err)
	}
	gotPreset, err := uiV2.GetUIPreset(ctx, preset.ID, userID)
	if err != nil || gotPreset.Title != marker+"_preset_title_v2" || gotPreset.Content != marker+"_preset_body_v2" {
		t.Fatalf("GetUIPreset = (%+v, %v)", gotPreset, err)
	}
	presetsList, err := uiV2.ListUIPresets(ctx, userID)
	if err != nil || len(presetsList) != 1 || presetsList[0].Content != marker+"_preset_body_v2" {
		t.Fatalf("ListUIPresets = (%+v, %v)", presetsList, err)
	}
	if _, err := uiWrong.GetUIPreset(ctx, preset.ID, userID); err == nil {
		t.Fatal("expected wrong key to fail GetUIPreset")
	}

	secMsgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'Secret holder', $5) RETURNING id
	`, thread.ID, teamID, agentID, sess.ID, now)
	secEnv, err := domain.SealSecret(ringV1, domain.SecretAAD(thread.ID), []byte("top-secret-value"))
	if err != nil {
		t.Fatalf("SealSecret: %v", err)
	}
	secNote := marker + "_secret_note"
	secRec, err := contentV1.CreateHumanSecret(ctx, domain.SecretRecord{
		MessageID:     secMsgID,
		ThreadID:      thread.ID,
		Note:          &secNote,
		EntrustedBy:   agentID,
		EntrustedAt:   now,
		ExpiresAt:     now.Add(time.Hour),
		AuthorAgent:   &agentID,
		AuthorSession: &sess.ID,
	}, secEnv)
	if err != nil {
		t.Fatalf("CreateHumanSecret: %v", err)
	}
	humanSecrets, err := contentV2.ListHumanSecrets(ctx, thread.ID, now, 10)
	if err != nil || len(humanSecrets) != 1 || humanSecrets[0].Label != secNote {
		t.Fatalf("ListHumanSecrets = (%+v, %v)", humanSecrets, err)
	}
	loadedRec, loadedEnv, err := contentV2.GetHumanSecretForUpdate(ctx, thread.ID, secRec.ID)
	if err != nil || loadedRec.Note == nil || *loadedRec.Note != secNote {
		t.Fatalf("GetHumanSecretForUpdate = (%+v, %v)", loadedRec, err)
	}
	plainVal, err := domain.OpenSecret(ringV2, domain.SecretAAD(thread.ID), loadedEnv)
	if err != nil || string(plainVal) != "top-secret-value" {
		t.Fatalf("secret_plaintexts envelope damaged: (%q, %v)", string(plainVal), err)
	}
	if _, err := contentWrong.ListHumanSecrets(ctx, thread.ID, now, 10); err == nil {
		t.Fatal("expected wrong key to fail ListHumanSecrets")
	}

	agSecMsgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'Agent secret holder', $5) RETURNING id
	`, thread.ID, teamID, humanAgentID, nil, now)
	agSecEnv, err := domain.SealSecret(ringV1, domain.SecretAAD(thread.ID), []byte("agent-secret-value"))
	if err != nil {
		t.Fatalf("SealSecret agent: %v", err)
	}
	agSecNote := marker + "_agent_secret_note"
	agSecRec, err := contentV1.CreateSecret(ctx, domain.SecretRecord{
		MessageID:   agSecMsgID,
		ThreadID:    thread.ID,
		Note:        &agSecNote,
		EntrustedBy: humanAgentID,
		EntrustedAt: now,
		ExpiresAt:   now.Add(time.Hour),
	}, agSecEnv, []int64{sess.ID})
	if err != nil {
		t.Fatalf("CreateSecret: %v", err)
	}
	gotAgRec, gotAgEnv, _, err := contentV2.GetSecretForRecipient(ctx, thread.ID, agSecRec.ID, sess.ID)
	if err != nil || gotAgRec.Note == nil || *gotAgRec.Note != agSecNote {
		t.Fatalf("GetSecretForRecipient = (%+v, %v)", gotAgRec, err)
	}
	plainAgVal, err := domain.OpenSecret(ringV2, domain.SecretAAD(thread.ID), gotAgEnv)
	if err != nil || string(plainAgVal) != "agent-secret-value" {
		t.Fatalf("agent secret_plaintexts envelope damaged: (%q, %v)", string(plainAgVal), err)
	}
	delivered, err := orchV2.FetchUndeliveredItems(ctx, domain.DeliverySessionState{SessionID: sess.ID, AgentID: agentID, OwnerUserID: userID}, 0, 0, 50)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems: %v", err)
	}
	sawDeliverySecret := false
	for _, item := range delivered {
		if item.Secret != nil && item.Secret.SecretID == agSecRec.ID && item.Secret.Note != nil && *item.Secret.Note == agSecNote {
			sawDeliverySecret = true
		}
	}
	if !sawDeliverySecret {
		t.Fatalf("FetchUndeliveredItems did not decrypt delivery secret note: %+v", delivered)
	}

	sw, err := orchV1.UpsertServedWelcome(ctx, domain.ServedWelcome{
		SessionID:     sess.ID,
		Tool:          "codex",
		Source:        "initial",
		Body:          marker + "_welcome_v1",
		Characters:    30,
		Bytes:         30,
		MaxCharacters: 4000,
		MaxBytes:      4000,
		ServedAt:      now,
	})
	if err != nil || sw.Body != marker+"_welcome_v1" {
		t.Fatalf("UpsertServedWelcome(v1) = (%+v, %v)", sw, err)
	}
	if _, err := orchV2.UpsertServedWelcome(ctx, domain.ServedWelcome{
		SessionID:     sess.ID,
		Tool:          "codex",
		Source:        "refresh",
		Body:          marker + "_welcome_v2",
		Characters:    30,
		Bytes:         30,
		MaxCharacters: 4000,
		MaxBytes:      4000,
		ServedAt:      now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("UpsertServedWelcome(v2): %v", err)
	}
	gotSW, err := sessV2.GetServedWelcome(ctx, sess.ID)
	if err != nil || gotSW.Body != marker+"_welcome_v2" {
		t.Fatalf("GetServedWelcome = (%+v, %v)", gotSW, err)
	}
	if _, err := sessWrong.GetServedWelcome(ctx, sess.ID); err == nil {
		t.Fatal("expected wrong key to fail GetServedWelcome")
	}

	checkedTables := make(map[string]int)
	for _, col := range domain.StoredTextInventory() {
		if col.Class != domain.ColumnClassContent || !slices.Contains(otherContentEncryptionTables000121, col.Table) {
			continue
		}
		rows, err := pool.Query(ctx, `SELECT COALESCE(`+col.Column+`::text, ''), content_key_id FROM `+col.Table)
		if err != nil {
			t.Fatalf("sweep %s.%s: %v", col.Table, col.Column, err)
		}
		rowCount := 0
		nonEmptyCount := 0
		for rows.Next() {
			var (
				rawVal string
				keyID  *string
			)
			if err := rows.Scan(&rawVal, &keyID); err != nil {
				rows.Close()
				t.Fatalf("scan sweep %s.%s: %v", col.Table, col.Column, err)
			}
			rowCount++
			if rawVal != "" {
				nonEmptyCount++
			}
			if strings.Contains(rawVal, marker) {
				rows.Close()
				t.Fatalf("plaintext marker leaked in raw %s.%s (key=%v): %s", col.Table, col.Column, keyID, rawVal)
			}
			if rawVal != "" && keyID == nil {
				rows.Close()
				t.Fatalf("non-empty %s.%s stored without content_key_id: %s", col.Table, col.Column, rawVal)
			}
			if col.SQLType == domain.StoredColumnJSONB && rawVal != "" && len(col.ClearKeys) > 0 {
				var obj map[string]json.RawMessage
				if err := json.Unmarshal([]byte(rawVal), &obj); err != nil {
					rows.Close()
					t.Fatalf("encrypted JSONB %s.%s not valid object: %v", col.Table, col.Column, err)
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatalf("iterate sweep %s.%s: %v", col.Table, col.Column, err)
		}
		if rowCount == 0 || nonEmptyCount == 0 {
			t.Fatalf("sweep found rows=%d nonEmpty=%d in %s.%s (must seed every content column)", rowCount, nonEmptyCount, col.Table, col.Column)
		}
		checkedTables[col.Table]++
	}
	if len(checkedTables) != len(otherContentEncryptionTables000121) {
		t.Fatalf("swept %d tables, want all %d tables of 000121", len(checkedTables), len(otherContentEncryptionTables000121))
	}
}
