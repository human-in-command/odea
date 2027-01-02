package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

func TestOrchestrationHandoffsAndActionsEncryption(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 29, 4, 30, 0, 0, time.UTC)

	keyV1 := strings.Repeat("81", 32)
	keyV2 := strings.Repeat("92", 32)
	wrongKey := strings.Repeat("a3", 32)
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
		VALUES ('orch-enc-u', 'Orch User', 'orch-enc@example.test', 'active') RETURNING id
	`)
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'orch-box', 'machine', $2) RETURNING id
	`, userID, now)
	instID := pgSeedOne(t, ctx, pool, `
		INSERT INTO installations (machine_id, tool, capabilities)
		VALUES ($1, 'codex', '{}'::jsonb) RETURNING id
	`, machID)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at)
		VALUES ($1, 'orch-worker', 'codex', 'perso/odea', $2, $2) RETURNING id
	`, machID, now)
	sess1 := pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, installation_id, started_at, last_seen_at)
		VALUES ($1, 'enc01', 'Dev1', 'codex', 'push', $2, $3, $3) RETURNING id
	`, agentID, instID, now)
	sess2 := pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, installation_id, started_at, last_seen_at)
		VALUES ($1, 'enc02', 'Dev2', 'codex', 'push', $2, $3, $3) RETURNING id
	`, agentID, instID, now)
	sessHib := pgSeedOne(t, ctx, pool, `
		INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, installation_id, started_at, ended_at, end_reason, last_seen_at)
		VALUES ($1, 'hib99', 'Sleeper', 'codex', 'push', $2, $3, $3, 'hibernated', $3) RETURNING id
	`, agentID, instID, now)

	orchV1 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	orchV2 := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	orchWrong := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)
	uiV1 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	uiV2 := postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	sessV2 := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	msgV2 := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	workerV1 := postgres.NewWorkerRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV1)
	workerV2 := postgres.NewWorkerRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	machV2 := postgres.NewMachineRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	authV2 := postgres.NewAuthRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, ringV2)
	authWrong := postgres.NewAuthRepo(pool).WithContentEncryption(domain.ContentEncryptionOn, wrongRing)

	spawnParams := []byte(`{"role":"LaunchRole","tool":"codex","level":"high","model":"gpt-5","brief":"UniqueSpawnBriefMarker1842","level_fallback":{"from":"max","to":"high"}}`)
	spawnAct, err := orchV1.CreateAction(ctx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: &instID,
		RequesterKind:        domain.RequesterKindOperator,
		RequesterHandle:      "orch@odea",
		Depth:                1,
		State:                domain.ActionStateRequested,
		Parameters:           spawnParams,
		RequestedAt:          now,
	})
	if err != nil {
		t.Fatalf("CreateAction: %v", err)
	}
	if !strings.Contains(string(spawnAct.Parameters), "UniqueSpawnBriefMarker1842") {
		t.Fatalf("CreateAction returned unreadable parameters: %s", string(spawnAct.Parameters))
	}
	var rawParams, rawKey string
	if err := pool.QueryRow(ctx, `SELECT parameters::text, COALESCE(content_key_id, '') FROM actions WHERE id = $1`, spawnAct.ID).Scan(&rawParams, &rawKey); err != nil {
		t.Fatalf("query raw spawn action: %v", err)
	}
	if rawKey != "v1" || strings.Contains(rawParams, "UniqueSpawnBriefMarker1842") || !strings.Contains(rawParams, `"_sealed"`) || !strings.Contains(rawParams, `"LaunchRole"`) {
		t.Fatalf("unexpected raw encrypted spawn action (key=%q): %s", rawKey, rawParams)
	}
	if _, err := orchWrong.GetActionByID(ctx, spawnAct.ID); err == nil {
		t.Fatal("expected wrong key to fail GetActionByID")
	}

	attached, err := orchV2.AttachSessionToSpawnAction(ctx, spawnAct.ID, sess1)
	if err != nil || !attached {
		t.Fatalf("AttachSessionToSpawnAction = (%v, %v)", attached, err)
	}
	completed, err := orchV2.CompleteAction(ctx, spawnAct.ID, domain.ActionStateDone, []byte(`{"message":"UniqueDoneMsgMarker1842"}`), now.Add(time.Minute))
	if err != nil {
		t.Fatalf("CompleteAction: %v", err)
	}
	if !strings.Contains(string(completed.Parameters), "UniqueSpawnBriefMarker1842") ||
		!strings.Contains(string(completed.Result), "UniqueDoneMsgMarker1842") ||
		!strings.Contains(string(completed.Result), `"session_id"`) {
		t.Fatalf("CompleteAction returned wrong decrypted payload: params=%s result=%s", completed.Parameters, completed.Result)
	}
	var rawResult string
	if err := pool.QueryRow(ctx, `SELECT parameters::text, result::text, COALESCE(content_key_id, '') FROM actions WHERE id = $1`, spawnAct.ID).Scan(&rawParams, &rawResult, &rawKey); err != nil {
		t.Fatalf("query raw completed action: %v", err)
	}
	if rawKey != "v2" || strings.Contains(rawParams, "UniqueSpawnBriefMarker1842") || strings.Contains(rawResult, "UniqueDoneMsgMarker1842") {
		t.Fatalf("completed action did not rotate/encrypt cleanly (key=%q): params=%s result=%s", rawKey, rawParams, rawResult)
	}

	launches, err := orchV2.ListRecentLaunches(ctx, userID, 10)
	if err != nil || len(launches) != 1 || !launches[0].Fallback || launches[0].Level != "high" {
		t.Fatalf("ListRecentLaunches = (%+v, %v)", launches, err)
	}

	silentAct, err := orchV1.CreateAction(ctx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: &instID,
		RequesterKind:        domain.RequesterKindOperator,
		RequesterHandle:      "orch@odea",
		Depth:                1,
		State:                domain.ActionStateDone,
		Parameters:           []byte(`{"role":"SilentRole","brief":"UniqueSilentBriefMarker1842"}`),
		Result:               []byte(`{"session_key":"silent-key-1","detail":"UniqueSilentDetailMarker1842"}`),
		RequestedAt:          now.Add(-10 * time.Minute),
		FinishedAt:           &now,
	})
	if err != nil {
		t.Fatalf("CreateAction silent: %v", err)
	}
	silentList, err := workerV2.ListSilentLaunches(ctx, now.Add(time.Minute), now.Add(-time.Hour))
	if err != nil || len(silentList) != 1 || !strings.Contains(string(silentList[0].Parameters), "UniqueSilentBriefMarker1842") {
		t.Fatalf("ListSilentLaunches = (%+v, %v)", silentList, err)
	}
	marked, err := workerV2.MarkSilentLaunchReported(ctx, silentAct.ID, now.Add(2*time.Minute))
	if err != nil || !marked {
		t.Fatalf("MarkSilentLaunchReported = (%v, %v)", marked, err)
	}
	gotSilent, err := orchV2.GetActionByID(ctx, silentAct.ID)
	if err != nil || !strings.Contains(string(gotSilent.Result), "UniqueSilentDetailMarker1842") || !strings.Contains(string(gotSilent.Result), `"silent_reported":true`) {
		t.Fatalf("silent action after report = (%+v, %v)", gotSilent, err)
	}

	pwID, err := orchV1.CreatePermissionWait(ctx, sess1, "2026-12-29T04:30:00Z", &domain.PermissionBlock{
		Tool:        "bash",
		Description: "UniquePermDescMarker1842",
	}, now)
	if err != nil {
		t.Fatalf("CreatePermissionWait: %v", err)
	}
	waitsBySession, err := orchV2.ListOpenPermissionWaitsBatch(ctx, []int64{sess1})
	waits := waitsBySession[sess1]
	if err != nil || len(waits) != 1 || !waits[0].HasDescription {
		t.Fatalf("ListOpenPermissionWaitsBatch = (%+v, %v)", waits, err)
	}
	seen1, err := uiV2.MarkPermissionWaitActionSeen(ctx, pwID, "orch@odea", now.Add(time.Minute))
	if err != nil || !seen1 {
		t.Fatalf("MarkPermissionWaitActionSeen(1) = (%v, %v)", seen1, err)
	}
	seen2, err := uiV2.MarkPermissionWaitActionSeen(ctx, pwID, "orch@odea", now.Add(2*time.Minute))
	if err != nil || seen2 {
		t.Fatalf("MarkPermissionWaitActionSeen(2) = (%v, %v), want false", seen2, err)
	}
	cards, err := uiV2.ListOpenPermissionWaitCards(ctx, userID)
	if err != nil || len(cards) != 1 || !cards[0].Seen || cards[0].Description != "UniquePermDescMarker1842" {
		t.Fatalf("ListOpenPermissionWaitCards = (%+v, %v)", cards, err)
	}
	closedPW, err := orchV2.ClosePermissionWait(ctx, pwID, domain.ActionStateDone, domain.PermissionWaitResult{
		Observed: "resolved",
		By:       "operator",
	}, now.Add(3*time.Minute))
	if err != nil || !closedPW {
		t.Fatalf("ClosePermissionWait = (%v, %v)", closedPW, err)
	}
	closedAct, err := orchV2.GetActionByID(ctx, pwID)
	if err != nil || strings.Contains(string(closedAct.Parameters), "description") || !strings.Contains(string(closedAct.Result), "resolved") {
		t.Fatalf("closed permission wait = (%s / %s, %v)", closedAct.Parameters, closedAct.Result, err)
	}

	handoffDue := now.Add(10 * time.Minute)
	hibHandoff, err := orchV1.CreateHandoff(ctx, domain.Handoff{
		SessionID:       sessHib,
		AgentID:         agentID,
		State:           domain.HandoffStateNote,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: "orch@odea",
		OwnerUserID:     &userID,
		Parameters:      []byte(`{"role":"Sleeper","brief":"UniqueHandoffBriefMarker1842"}`),
		Reason:          "UniqueHandoffReasonMarker1842",
		RequestedAt:     now,
		DueAt:           &handoffDue,
		TriggerKind:     "hibernate",
	})
	if err != nil {
		t.Fatalf("CreateHandoff: %v", err)
	}
	noteText := "UniqueHibNoteMarker1842 é"
	hibUpdated, err := orchV2.UpdateHandoffNoteAndHibernate(ctx, hibHandoff.ID, noteText, now.Add(time.Minute))
	if err != nil || hibUpdated.HandoffNote != noteText || hibUpdated.Reason != "UniqueHandoffReasonMarker1842" {
		t.Fatalf("UpdateHandoffNoteAndHibernate = (%+v, %v)", hibUpdated, err)
	}
	var rawNote, rawReason, rawHParams, rawHKey string
	if err := pool.QueryRow(ctx, `SELECT handoff_note, reason, parameters::text, COALESCE(content_key_id, '') FROM handoffs WHERE id = $1`, hibHandoff.ID).Scan(&rawNote, &rawReason, &rawHParams, &rawHKey); err != nil {
		t.Fatalf("query raw handoff: %v", err)
	}
	if rawHKey != "v2" || strings.Contains(rawNote, "UniqueHibNoteMarker1842") || strings.Contains(rawReason, "UniqueHandoffReasonMarker1842") || strings.Contains(rawHParams, "UniqueHandoffBriefMarker1842") {
		t.Fatalf("raw handoff leaked plaintext (key=%q)", rawHKey)
	}
	uiNote, err := uiV2.GetUIHandoffNote(ctx, hibHandoff.ID, userID)
	if err != nil || uiNote.Note == nil || *uiNote.Note != noteText {
		t.Fatalf("GetUIHandoffNote = (%+v, %v)", uiNote, err)
	}
	hibList, err := msgV2.ListHibernatedHandoffs(ctx, []int64{sessHib})
	if err != nil || len(hibList) != 1 || !hibList[0].HasNote {
		t.Fatalf("ListHibernatedHandoffs = (%+v, %v)", hibList, err)
	}
	uiSess, err := sessV2.ListUISessions(ctx, userID)
	if err != nil {
		t.Fatalf("ListUISessions: %v", err)
	}
	foundHib := false
	for _, s := range uiSess {
		if s.ID == sessHib {
			foundHib = true
			if s.HandoffHasNote == nil || !*s.HandoffHasNote || s.HandoffReason == nil || *s.HandoffReason != "UniqueHandoffReasonMarker1842" {
				t.Fatalf("ListUISessions handoff mismatch: %+v", s)
			}
		}
	}
	if !foundHib {
		t.Fatal("ListUISessions did not return hibernated session")
	}
	ovSess, err := uiV2.ListOverviewSessions(ctx, userID, now.Add(2*time.Minute), now.Add(-30*time.Minute), now.Add(-time.Hour), false)
	if err != nil {
		t.Fatalf("ListOverviewSessions: %v", err)
	}
	for _, s := range ovSess {
		if s.ID == sessHib && (s.HandoffNoteChars == nil || *s.HandoffNoteChars != len([]rune(noteText))) {
			t.Fatalf("ListOverviewSessions HandoffNoteChars = %v, want %d", s.HandoffNoteChars, len([]rune(noteText)))
		}
	}
	bundle, err := uiV2.LoadOverviewSessionsBundle(ctx, uiports.UIOverviewSessionsBundleRequest{
		UserID:          userID,
		Now:             now.Add(2 * time.Minute),
		PresenceCut:     now.Add(-30 * time.Minute),
		WindowStart:     now.Add(-time.Hour),
		RecentCutoff:    now.Add(-10 * time.Minute),
		WorkWindowStart: domain.OverviewWorkWindowStart(now.Add(2*time.Minute), 6),
		WorkBuckets:     6,
	})
	if err != nil {
		t.Fatalf("LoadOverviewSessionsBundle: %v", err)
	}
	for _, s := range bundle.Sessions {
		if s.ID == sessHib && (s.HandoffNoteChars == nil || *s.HandoffNoteChars != len([]rune(noteText))) {
			t.Fatalf("bundle HandoffNoteChars = %v, want %d", s.HandoffNoteChars, len([]rune(noteText)))
		}
	}

	autoH, err := workerV1.CreateAutoHandoff(ctx, domain.Handoff{
		SessionID:       sess2,
		AgentID:         agentID,
		State:           domain.HandoffStateNote,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: "odea",
		OwnerUserID:     &userID,
		Parameters:      []byte(`{"role":"Dev2","brief":"UniqueRescueBriefMarker1842"}`),
		Reason:          "UniqueAutoReasonMarker1842",
		RequestedAt:     now,
		DueAt:           &handoffDue,
		TriggerKind:     "auto",
	})
	if err != nil {
		t.Fatalf("CreateAutoHandoff: %v", err)
	}
	rescued, err := workerV2.UpdateHandoffRescueLaunch(ctx, autoH.ID, "UniqueRescueNoteMarker1842", spawnAct.ID, now.Add(time.Minute))
	if err != nil || !rescued {
		t.Fatalf("UpdateHandoffRescueLaunch = (%v, %v)", rescued, err)
	}
	gotAuto, err := orchV2.GetHandoffByID(ctx, autoH.ID)
	if err != nil || gotAuto.HandoffNote != "UniqueRescueNoteMarker1842" || !strings.Contains(string(gotAuto.Parameters), `"credit_switch":true`) || !strings.Contains(string(gotAuto.Parameters), "UniqueRescueBriefMarker1842") {
		t.Fatalf("rescued handoff = (%+v, %v)", gotAuto, err)
	}
	abandoned, err := orchV2.AbandonHandoff(ctx, autoH.ID, domain.HandoffAbandonCause("note_expired"), "UniqueAbandonReasonMarker1842", now.Add(2*time.Minute))
	if err != nil || !abandoned {
		t.Fatalf("AbandonHandoff = (%v, %v)", abandoned, err)
	}
	forYou, err := uiV1.GetForYou(ctx, userID, now.Add(3*time.Minute))
	if err == nil {
		t.Fatalf("expected v1 UI repo to fail reading v2-rotated handoff reason, got %+v", forYou.UnseenHandoffs)
	}
	forYouV2, err := uiV2.GetForYou(ctx, userID, now.Add(3*time.Minute))
	if err != nil || len(forYouV2.UnseenHandoffs) != 1 || forYouV2.UnseenHandoffs[0].Reason != "UniqueAbandonReasonMarker1842" {
		t.Fatalf("GetForYou unseen handoffs = (%+v, %v)", forYouV2.UnseenHandoffs, err)
	}

	pendingOrder, err := orchV1.CreateAction(ctx, domain.Action{
		Type:                 domain.ActionTypeSessionSpawn,
		TargetInstallationID: &instID,
		RequesterKind:        domain.RequesterKindOperator,
		RequesterHandle:      "orch@odea",
		Depth:                1,
		State:                domain.ActionStateRequested,
		Parameters:           []byte(`{"role":"RetiredBoxRole","brief":"UniqueRetiredOrderMarker1842"}`),
		RequestedAt:          now,
	})
	if err != nil {
		t.Fatalf("CreateAction pendingOrder: %v", err)
	}
	if err := machV2.BringMachineBack(ctx, machID, now.Add(4*time.Minute)); err != nil {
		t.Fatalf("BringMachineBack: %v", err)
	}
	cancelledOrder, err := orchV2.GetActionByID(ctx, pendingOrder.ID)
	if err != nil || cancelledOrder.State != domain.ActionStateCancelled || !strings.Contains(string(cancelledOrder.Parameters), "UniqueRetiredOrderMarker1842") {
		t.Fatalf("cancelled order = (%+v, %v)", cancelledOrder, err)
	}
	var orderRes map[string]string
	if err := json.Unmarshal(cancelledOrder.Result, &orderRes); err != nil || orderRes["reason"] != "machine_retired" {
		t.Fatalf("cancelled order result = %s (%v)", string(cancelledOrder.Result), err)
	}
	var rawOrderRes string
	if err := pool.QueryRow(ctx, `SELECT result::text FROM actions WHERE id = $1`, pendingOrder.ID).Scan(&rawOrderRes); err != nil {
		t.Fatalf("query raw cancelled order result: %v", err)
	}
	if strings.Contains(rawOrderRes, "machine_retired") {
		t.Fatalf("BringMachineBack wrote plaintext result on encrypted action: %s", rawOrderRes)
	}

	orchOff := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ringV1)
	noInstAct, err := orchOff.CreateAction(ctx, domain.Action{
		Type:            domain.ActionTypeSessionSpawn,
		RequesterKind:   domain.RequesterKindOperator,
		RequesterHandle: "orch@odea",
		Depth:           1,
		State:           domain.ActionStateRequested,
		Parameters:      []byte(fmt.Sprintf(`{"machine_id":%d,"role":"NoInstRole","brief":"UniqueNoInstSpawnBrief1842"}`, machID)),
		RequestedAt:     now,
	})
	if err != nil {
		t.Fatalf("CreateAction without target_installation_id: %v", err)
	}
	noInstAttached, err := orchV2.AttachSessionToSpawnAction(ctx, noInstAct.ID, sess2)
	if err != nil || !noInstAttached {
		t.Fatalf("AttachSessionToSpawnAction(no inst) = (%v, %v)", noInstAttached, err)
	}
	gotNoInst, err := orchV2.GetActionByID(ctx, noInstAct.ID)
	if err != nil {
		t.Fatalf("GetActionByID after attach(no inst): %v", err)
	}
	if !strings.Contains(string(gotNoInst.Parameters), "UniqueNoInstSpawnBrief1842") || !strings.Contains(string(gotNoInst.Result), `"session_id"`) {
		t.Fatalf("attached no-inst action payload = params:%s result:%s", gotNoInst.Parameters, gotNoInst.Result)
	}
	var rawNoInstParams, rawNoInstKey string
	if err := pool.QueryRow(ctx, `SELECT parameters::text, COALESCE(content_key_id, '') FROM actions WHERE id = $1`, noInstAct.ID).Scan(&rawNoInstParams, &rawNoInstKey); err != nil {
		t.Fatalf("query raw no-inst action: %v", err)
	}
	if rawNoInstKey != "v2" || strings.Contains(rawNoInstParams, "UniqueNoInstSpawnBrief1842") {
		t.Fatalf("attached no-inst action did not re-seal cleanly (key=%q): %s", rawNoInstKey, rawNoInstParams)
	}

	tele, err := authV2.GetHandoffsTelemetry(ctx, 10)
	if err != nil {
		t.Fatalf("GetHandoffsTelemetry: %v", err)
	}
	foundHibReason, foundAutoReason := false, false
	for _, rec := range tele.Recent {
		if rec.ID == hibHandoff.ID && rec.Reason == "UniqueHandoffReasonMarker1842" {
			foundHibReason = true
		}
		if rec.ID == autoH.ID && rec.Reason == "UniqueAbandonReasonMarker1842" {
			foundAutoReason = true
		}
	}
	if !foundHibReason || !foundAutoReason {
		t.Fatalf("GetHandoffsTelemetry did not decrypt handoff reasons: %+v", tele.Recent)
	}
	if _, err := authWrong.GetHandoffsTelemetry(ctx, 10); err == nil {
		t.Fatal("expected wrong key to fail GetHandoffsTelemetry")
	}
}
