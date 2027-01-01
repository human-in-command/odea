package messaging_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

func TestWave3Lot3B_BlindWriteGuardAndReceipts(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	_, aCode, _ := h.DeclareSession(t, "bw-author")
	bSID, bCode, bAgent := h.DeclareSession(t, "bw-poll")
	cSID, cCode, _ := h.DeclareSession(t, "bw-push")

	if _, err := h.Pool.Exec(ctx, `UPDATE sessions SET wake_mode = 'poll' WHERE id = $1`, bSID); err != nil {
		t.Fatalf("set poll mode: %v", err)
	}
	if _, err := h.Pool.Exec(ctx, `
		UPDATE sessions SET wake_mode = 'push', deliverer = 'connector', deliverer_at = $2
		WHERE id = $1
	`, cSID, h.Clk.Now()); err != nil {
		t.Fatalf("set push mode: %v", err)
	}

	if err := postgres.ConsolidateRetiredColumns(ctx, h.Pool); err != nil {
		t.Fatalf("consolidate retired columns: %v", err)
	}
	tid := h.OpenThread(t, "Blind write thread", 0,
		"bw-author@workstation#"+aCode,
		"bw-poll@workstation#"+bCode,
		"bw-push@workstation#"+cCode,
	)

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Please check the deployment status.",
		"request": map[string]any{
			"recipients": []string{"bw-poll@workstation#" + bCode},
		},
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var postA struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &postA); err != nil {
		t.Fatalf("decode postA: %v", err)
	}
	reqMsgID := postA.Message.ID

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Blind reply from B",
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusConflict)
	if code := testhttp.ErrCode(raw); code != "not_received" {
		t.Fatalf("blind write error code = %q, want not_received; body=%s", code, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Operator note",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Push session note",
	}, h.SessionHeaders(cCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var postC struct {
		PendingDelivery     []string `json:"pending_delivery"`
		PendingDeliveryNote string   `json:"pending_delivery_note"`
	}
	if err := json.Unmarshal(raw, &postC); err != nil {
		t.Fatalf("decode postC: %v", err)
	}
	if len(postC.PendingDelivery) == 0 || postC.PendingDeliveryNote == "" {
		t.Fatalf("expected pending_delivery for push session, got %+v", postC)
	}
	if n := h.Count(t, `SELECT count(*) FROM thread_receipts WHERE session_id = $1 AND thread_id = $2`, cSID, tid); n != 0 {
		t.Fatalf("PostMessage must not advance thread_receipts for push session (rows=%d)", n)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", tid), nil, h.SessionHeaders(cCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	if n := h.Count(t, `SELECT count(*) FROM thread_receipts WHERE session_id = $1 AND thread_id = $2`, cSID, tid); n != 0 {
		t.Fatalf("ListMessages must not advance thread_receipts for push-delivered session (rows=%d)", n)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", tid), nil, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	if n := h.Count(t, `SELECT count(*) FROM thread_receipts WHERE session_id = $1 AND thread_id = $2 AND received_upto >= $3`, bSID, tid, reqMsgID); n != 1 {
		t.Fatalf("ListMessages must advance thread_receipts for polling session")
	}
	if n := h.Count(t, `SELECT count(*) FROM request_statuses WHERE message_id = $1 AND agent_id = $2 AND received_at IS NOT NULL`, reqMsgID, bAgent); n != 1 {
		t.Fatalf("ListMessages must set request_statuses.received_at for polling recipient")
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Caught-up reply from B",
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
}

func TestWave3Lot3B_GetRequestOptionsAndReadsFrom(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	_, aCode, _ := h.DeclareSession(t, "req-author")
	_, bCode, bAgent := h.DeclareSession(t, "req-late")
	bSID := int64(0)
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM sessions WHERE code = $1`, bCode).Scan(&bSID); err != nil {
		t.Fatalf("lookup session B: %v", err)
	}

	tid := h.OpenThread(t, "Request options thread", 0, "req-author@workstation#"+aCode)

	var humanHandle string
	if err := h.Pool.QueryRow(ctx, `SELECT name || '@odea' FROM agents WHERE agent_type = 'human' AND user_id = $1 LIMIT 1`, h.OwnerUserID).Scan(&humanHandle); err != nil {
		var humanID int64
		if err := h.Pool.QueryRow(ctx, `
			INSERT INTO agents (name, machine_id, agent_type, user_id)
			VALUES ('owner', $1, 'human', $2)
			RETURNING id
		`, h.MachineID, h.OwnerUserID).Scan(&humanID); err != nil {
			t.Fatalf("create human agent: %v", err)
		}
		humanHandle = "owner@odea"
	}

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Choose the rollout strategy for the upcoming deployment window across all nodes.",
		"request": map[string]any{
			"recipients":  []string{humanHandle},
			"question":    true,
			"confirm":     true,
			"options":     []string{"Canary rollout", "Full rollout"},
			"recommended": 0,
		},
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var postOut struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &postOut); err != nil {
		t.Fatalf("decode question: %v", err)
	}
	reqID := postOut.Message.ID

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/answer", map[string]any{
		"request_id": reqID,
		"options":    []int{0},
		"body":       "Proceed with canary",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/requests/%d", reqID), nil, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var reqView struct {
		Answer *struct {
			Options []int  `json:"options"`
			Body    string `json:"body"`
		} `json:"answer"`
	}
	if err := json.Unmarshal(raw, &reqView); err != nil {
		t.Fatalf("decode request view: %v; body=%s", err, string(raw))
	}
	if reqView.Answer == nil || len(reqView.Answer.Options) != 1 || reqView.Answer.Options[0] != 0 {
		t.Fatalf("answer.options = %+v, want [0]; body=%s", reqView.Answer, string(raw))
	}

	if _, err := h.Pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from)
		VALUES ($1, $2, $3, 'member', now(), $4)
	`, tid, bAgent, bSID, reqID+1); err != nil {
		t.Fatalf("add late participant: %v", err)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/requests/%d", reqID), nil, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)
}

func TestWave3Lot3B_UIQuestionAnswerAndCloseGuards(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	_, aCode, _ := h.DeclareSession(t, "q-author")
	_, bCode, bAgent := h.DeclareSession(t, "q-agent")
	tid := h.OpenThread(t, "UI Question guards", 0, "q-author@workstation#"+aCode, "q-agent@workstation#"+bCode)

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Agent-only request",
		"request": map[string]any{
			"recipients": []string{"q-agent@workstation#" + bCode},
		},
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var agentReq struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &agentReq)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/answer", map[string]any{
		"request_id": agentReq.Message.ID,
		"body":       "Trying to answer agent request",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusForbidden)
	if code := testhttp.ErrCode(raw); code != "not_recipient" {
		t.Fatalf("answer non-recipient code = %q, want not_recipient", code)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/question/%d/close", agentReq.Message.ID), map[string]any{
		"comment": "obsolete",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusForbidden)
	if code := testhttp.ErrCode(raw); code != "not_recipient" {
		t.Fatalf("close non-recipient code = %q, want not_recipient", code)
	}

	var humanID int64
	var humanName string
	if err := h.Pool.QueryRow(ctx, `SELECT id, name FROM agents WHERE agent_type = 'human' AND user_id = $1 LIMIT 1`, h.OwnerUserID).Scan(&humanID, &humanName); err != nil {
		if err := h.Pool.QueryRow(ctx, `
			INSERT INTO agents (name, machine_id, agent_type, user_id)
			VALUES ('owner', $1, 'human', $2)
			RETURNING id, name
		`, h.MachineID, h.OwnerUserID).Scan(&humanID, &humanName); err != nil {
			t.Fatalf("create human: %v", err)
		}
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Shared request for human and agent",
		"request": map[string]any{
			"recipients": []string{humanName + "@odea", "q-agent@workstation#" + bCode},
		},
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var sharedReq struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &sharedReq)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/answer", map[string]any{
		"request_id": sharedReq.Message.ID,
		"body":       "Human approves",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	if n := h.Count(t, `SELECT count(*) FROM request_statuses WHERE message_id = $1 AND agent_id = $2 AND done_at IS NOT NULL`, sharedReq.Message.ID, humanID); n != 1 {
		t.Fatalf("human request_status must be marked done")
	}
	if n := h.Count(t, `SELECT count(*) FROM request_statuses WHERE message_id = $1 AND agent_id = $2 AND done_at IS NULL`, sharedReq.Message.ID, bAgent); n != 1 {
		t.Fatalf("co-recipient agent request_status must remain open (done_at IS NULL)")
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", tid), nil, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Another question for closed-thread check",
		"request": map[string]any{
			"recipients": []string{humanName + "@odea"},
			"additional": true,
		},
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var closedQ struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &closedQ)

	if _, err := h.Pool.Exec(ctx, `UPDATE threads SET state = 'closed', closed_at = now(), closed_reason = 'operator' WHERE id = $1`, tid); err != nil {
		t.Fatalf("close thread: %v", err)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/answer", map[string]any{
		"request_id": closedQ.Message.ID,
		"body":       "Late answer",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusConflict)
	if code := testhttp.ErrCode(raw); code != "thread_closed" {
		t.Fatalf("closed thread answer code = %q, want thread_closed", code)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/question/%d/close", closedQ.Message.ID), map[string]any{
		"comment": "closing",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusConflict)
	if code := testhttp.ErrCode(raw); code != "thread_closed" {
		t.Fatalf("closed thread close code = %q, want thread_closed", code)
	}
}

func TestWave3Lot3B_CreateDecisionGuards(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	aSID, aCode, aAgent := h.DeclareSession(t, "dec-holder")
	_, bCode, bAgent := h.DeclareSession(t, "dec-other")
	tid := h.OpenThread(t, "Decisions thread", 0, "dec-holder@workstation#"+aCode, "dec-other@workstation#"+bCode)

	var bobUserID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin)
		VALUES ('bob-u', 'Bob', 'bob-u@example.test', FALSE)
		RETURNING id
	`).Scan(&bobUserID); err != nil {
		t.Fatalf("create bob user: %v", err)
	}
	var h1ID, h2ID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO agents (name, machine_id, agent_type, repo, user_id)
		VALUES ('alice', $1, 'human', 'none', $2)
		RETURNING id
	`, h.MachineID, h.OwnerUserID).Scan(&h1ID); err != nil {
		t.Fatalf("create human 1: %v", err)
	}
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO agents (name, machine_id, agent_type, repo, user_id)
		VALUES ('bob', $1, 'human', 'none', $2)
		RETURNING id
	`, h.MachineID, bobUserID).Scan(&h2ID); err != nil {
		t.Fatalf("create human 2: %v", err)
	}
	for _, hid := range []int64{h1ID, h2ID} {
		if _, err := h.Pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, role, joined_at, reads_from)
			VALUES ($1, $2, 'member', now(), 0)
		`, tid, hid); err != nil {
			t.Fatalf("add human participant: %v", err)
		}
	}

	if _, err := h.Pool.Exec(ctx, `
		UPDATE threads SET mandate_holder = $1, mandate_session = $2, mandate_since = now()
		WHERE id = $3
	`, aAgent, aSID, tid); err != nil {
		t.Fatalf("set mandate: %v", err)
	}

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":          "Ship v2 on Friday",
		"said_by_human": true,
		"said_by":       "alice",
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusForbidden)
	if code := testhttp.ErrCode(raw); code != "not_mandate_holder" {
		t.Fatalf("non-mandate code = %q, want not_mandate_holder; body=%s", code, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":          "Ambiguous human decision",
		"said_by_human": true,
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusUnprocessableEntity)
	if code := testhttp.ErrCode(raw); code != "human_required" {
		t.Fatalf("multi-human code = %q, want human_required; body=%s", code, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":    "Agent named as human",
		"said_by": "dec-other@workstation",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusUnprocessableEntity)
	if code := testhttp.ErrCode(raw); code != "invalid_field" {
		t.Fatalf("non-human said_by code = %q, want invalid_field; body=%s", code, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":    "Use PostgreSQL 17",
		"said_by": "alice",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var decOut struct {
		SaidByHuman bool `json:"said_by_human"`
		SaidBy      struct {
			ID     int64  `json:"id"`
			Handle string `json:"handle"`
		} `json:"said_by"`
	}
	if err := json.Unmarshal(raw, &decOut); err != nil {
		t.Fatalf("decode decision: %v", err)
	}
	if !decOut.SaidByHuman || decOut.SaidBy.ID != h1ID || decOut.SaidBy.Handle != "alice@odea" {
		t.Fatalf("unexpected decision said_by: %+v", decOut)
	}
	// Legacy @agora suffix is refused (no compatibility alias).
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":    "Legacy suffix must be rejected",
		"said_by": "alice@agora",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusUnprocessableEntity)

	otherTID := h.OpenThread(t, "Other thread", 0, "dec-holder@workstation#"+aCode)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", otherTID), map[string]any{
		"content": "Other thread message",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var otherMsg struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &otherMsg)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":       "Cross-thread message ref",
		"message_id": otherMsg.Message.ID,
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Message in tid",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var tidMsg struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &tidMsg)

	if _, err := h.Pool.Exec(ctx, `UPDATE thread_participants SET reads_from = $1 WHERE thread_id = $2 AND agent_id = $3`, tidMsg.Message.ID+1, tid, bAgent); err != nil {
		t.Fatalf("set reads_from: %v", err)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/decisions", tid), map[string]any{
		"text":       "Pre-history message ref",
		"message_id": tidMsg.Message.ID,
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)
}

func TestWave3Lot3B_HiddenAndErasedMessagesAndSecrets(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	_, aCode, _ := h.DeclareSession(t, "vis-a")
	bSID, bCode, _ := h.DeclareSession(t, "vis-b")
	tid := h.OpenThread(t, "Tombstone thread", 0, "vis-a@workstation#"+aCode, "vis-b@workstation#"+bCode)

	var humanID int64
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM agents WHERE agent_type = 'human' AND user_id = $1 LIMIT 1`, h.OwnerUserID).Scan(&humanID); err != nil {
		if err := h.Pool.QueryRow(ctx, `
			INSERT INTO agents (name, machine_id, agent_type, user_id)
			VALUES ('owner', $1, 'human', $2)
			RETURNING id
		`, h.MachineID, h.OwnerUserID).Scan(&humanID); err != nil {
			t.Fatalf("create human: %v", err)
		}
	}
	_, _ = h.Pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, role, joined_at, reads_from)
		VALUES ($1, $2, 'member', now(), 0) ON CONFLICT DO NOTHING
	`, tid, humanID)

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Sensitive draft to hide",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var hiddenMsg struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &hiddenMsg)
	if _, err := h.Pool.Exec(ctx, `UPDATE messages SET archived_at = now(), archived_by = 'vis-a@workstation' WHERE id = $1`, hiddenMsg.Message.ID); err != nil {
		t.Fatalf("hide message: %v", err)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/secrets", tid), map[string]any{
		"secret": "top-secret-token-xyz", "note": "deploy key", "recipient_session_ids": []int64{bSID},
	}, h.SessionHeaders(aCode))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("entrust status=%d body=%s", resp.StatusCode, string(raw))
	}
	var secretMsgID, secretID int64
	if err := h.Pool.QueryRow(ctx, `SELECT id, message_id FROM secrets WHERE thread_id = $1`, tid).Scan(&secretID, &secretMsgID); err != nil {
		t.Fatalf("lookup secret: %v", err)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/threads/%d/messages/%d/erase", tid, secretMsgID), map[string]any{
		"reason": "leaked credential",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	if n := h.Count(t, `SELECT count(*) FROM secret_plaintexts WHERE secret_id = $1`, secretID); n != 0 {
		t.Fatalf("secret_plaintexts must be empty after message erase")
	}
	if n := h.Count(t, `SELECT count(*) FROM secrets WHERE id = $1 AND erased_at IS NOT NULL AND erased_reason = 'message_deleted'`, secretID); n != 1 {
		t.Fatalf("secrets row must be marked erased with erased_reason='message_deleted'")
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", tid), nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var page struct {
		Items []struct {
			ID      int64  `json:"id"`
			Content string `json:"content"`
			Deleted bool   `json:"deleted"`
			Hidden  bool   `json:"hidden"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("decode messages page: %v", err)
	}
	foundHidden, foundDeleted := false, false
	for _, it := range page.Items {
		if it.ID == hiddenMsg.Message.ID {
			foundHidden = true
			if !it.Hidden || it.Content != "" {
				t.Fatalf("hidden message must be placeholder (hidden=true, content=''), got %+v", it)
			}
		}
		if it.ID == secretMsgID {
			foundDeleted = true
			if !it.Deleted || it.Content != "" {
				t.Fatalf("erased message must be tombstone (deleted=true, content=''), got %+v", it)
			}
		}
	}
	if !foundHidden || !foundDeleted {
		t.Fatalf("expected both hidden (%v) and deleted (%v) messages in place", foundHidden, foundDeleted)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0&hidden=true", tid), nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	_ = json.Unmarshal(raw, &page)
	for _, it := range page.Items {
		if it.ID == hiddenMsg.Message.ID && it.Content != "Sensitive draft to hide" {
			t.Fatalf("hidden=true must reveal content, got %q", it.Content)
		}
	}
}

func TestWave3Lot3B_ReplyToReadsFromAndDefault(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	_, aCode, _ := h.DeclareSession(t, "rep-a")
	bSID, bCode, bAgent := h.DeclareSession(t, "rep-b")
	if _, err := h.Pool.Exec(ctx, `UPDATE sessions SET wake_mode = 'poll' WHERE id = $1`, bSID); err != nil {
		t.Fatalf("set poll: %v", err)
	}
	tid := h.OpenThread(t, "Reply-to thread", 0, "rep-a@workstation#"+aCode, "rep-b@workstation#"+bCode)

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "First message from A",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var m1 struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &m1)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Second message from A",
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var m2 struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &m2)

	if _, err := h.Pool.Exec(ctx, `UPDATE thread_participants SET reads_from = $1 WHERE thread_id = $2 AND agent_id = $3`, m2.Message.ID, tid, bAgent); err != nil {
		t.Fatalf("set reads_from: %v", err)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/messages?after=0", tid), nil, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content":  "Replying before reads_from",
		"reply_to": m1.Message.ID,
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)
	if code := testhttp.ErrCode(raw); code != "unknown_reply_to" {
		t.Fatalf("reply_to < reads_from code = %q, want unknown_reply_to", code)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Default reply from B",
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var defOut struct {
		Message struct {
			ReplyTo          *int64 `json:"reply_to"`
			ReplyToDefaulted bool   `json:"reply_to_defaulted"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &defOut)
	if defOut.Message.ReplyTo == nil || *defOut.Message.ReplyTo != m2.Message.ID || !defOut.Message.ReplyToDefaulted {
		t.Fatalf("expected default reply_to=%d defaulted=true, got %+v", m2.Message.ID, defOut.Message)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content":  "Standalone note from B",
		"reply_to": nil,
	}, h.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var nullOut struct {
		Message struct {
			ReplyTo          *int64 `json:"reply_to"`
			ReplyToDefaulted bool   `json:"reply_to_defaulted"`
		} `json:"message"`
	}
	_ = json.Unmarshal(raw, &nullOut)
	if nullOut.Message.ReplyTo != nil || nullOut.Message.ReplyToDefaulted {
		t.Fatalf("explicit reply_to:null must stay nil/false, got %+v", nullOut.Message)
	}
}

func TestWave3Lot3B_AccessDefaultsNotOperableAndRefersTo(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	aSID, aCode, aAgent := h.DeclareSession(t, "acc-a")
	_, bCode, _ := h.DeclareSession(t, "acc-b")

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject":      "Personal default access",
		"participants": []string{"acc-b@workstation#" + bCode},
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var personalTh struct {
		ID     int64  `json:"id"`
		Access string `json:"access"`
	}
	_ = json.Unmarshal(raw, &personalTh)
	if personalTh.Access != "free" {
		t.Fatalf("personal thread default access = %q, want free", personalTh.Access)
	}

	teamID := h.TeamID(t)
	h.GrantAvailability(t, aAgent, teamID, "open", aSID)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject": "Team free forbidden",
		"team_id": teamID,
		"access":  "free",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusConflict)
	if code := testhttp.ErrCode(raw); code != "team_access" {
		t.Fatalf("team free creation code = %q, want team_access; body=%s", code, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject": "Team default access",
		"team_id": teamID,
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var teamTh struct {
		ID     int64  `json:"id"`
		Access string `json:"access"`
	}
	_ = json.Unmarshal(raw, &teamTh)
	if teamTh.Access != "invitation" {
		t.Fatalf("team thread default access = %q, want invitation", teamTh.Access)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPut, fmt.Sprintf("/api/v3/ui/threads/%d/access", teamTh.ID), map[string]any{
		"access": "free",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusConflict)
	if code := testhttp.ErrCode(raw); code != "team_access" {
		t.Fatalf("UI set team access free code = %q, want team_access", code)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPut, fmt.Sprintf("/api/v3/threads/%d/access", teamTh.ID), map[string]any{
		"access": "free",
	}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusConflict)
	if code := testhttp.ErrCode(raw); code != "team_access" {
		t.Fatalf("v3 set team access free code = %q, want team_access", code)
	}

	var otherUserID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin)
		VALUES ('other-u', 'Other User', 'other-u@example.test', FALSE)
		RETURNING id
	`).Scan(&otherUserID); err != nil {
		t.Fatalf("create other user: %v", err)
	}
	var otherMachID, otherAgentID, privateThreadID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO machines (name, kind, owner_user_id) VALUES ('other-box', 'machine', $1) RETURNING id
	`, otherUserID).Scan(&otherMachID); err != nil {
		t.Fatalf("create other machine: %v", err)
	}
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO agents (name, machine_id, agent_type, repo, user_id) VALUES ('other-human', $1, 'human', 'none', $2) RETURNING id
	`, otherMachID, otherUserID).Scan(&otherAgentID); err != nil {
		t.Fatalf("create other agent: %v", err)
	}
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO threads (type, subject, created_by, state, scope, owner_user_id, access)
		VALUES ('closed', 'Private other thread', $1, 'open', 'personal', $2, 'invitation')
		RETURNING id
	`, otherAgentID, otherUserID).Scan(&privateThreadID); err != nil {
		t.Fatalf("create private thread: %v", err)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject":      "Unauthorized refers_to",
		"participants": []string{"acc-b@workstation#" + bCode},
		"refers_to":    privateThreadID,
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject":      "Valid refers_to",
		"participants": []string{"acc-b@workstation#" + bCode},
		"refers_to":    personalTh.ID,
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)

	var h1HumanID int64
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM agents WHERE agent_type = 'human' AND user_id = $1 LIMIT 1`, h.OwnerUserID).Scan(&h1HumanID); err != nil {
		if err := h.Pool.QueryRow(ctx, `
			INSERT INTO agents (name, machine_id, agent_type, repo, user_id)
			VALUES ('owner', $1, 'human', 'none', $2) RETURNING id
		`, h.MachineID, h.OwnerUserID).Scan(&h1HumanID); err != nil {
			t.Fatalf("create owner human: %v", err)
		}
	}
	if _, err := h.Pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, role, joined_at, reads_from)
		VALUES ($1, $2, 'member', now(), 0) ON CONFLICT DO NOTHING
	`, teamTh.ID, h1HumanID); err != nil {
		t.Fatalf("add human to team thread: %v", err)
	}
	if _, err := h.Pool.Exec(ctx, `UPDATE users SET platform_admin = FALSE WHERE id = $1`, h.OwnerUserID); err != nil {
		t.Fatalf("set platform_admin false: %v", err)
	}
	if _, err := h.Pool.Exec(ctx, `
		UPDATE memberships SET role = 'guest'
		WHERE user_id = $1 AND organization_id = (SELECT organization_id FROM teams WHERE id = $2)
	`, h.OwnerUserID, teamID); err != nil {
		t.Fatalf("set guest role: %v", err)
	}

	for _, tc := range []struct {
		name string
		path string
		body map[string]any
	}{
		{"close", fmt.Sprintf("/api/v3/admin/threads/%d/close", teamTh.ID), map[string]any{"conclusion": "nope"}},
		{"reopen", fmt.Sprintf("/api/v3/admin/threads/%d/reopen", teamTh.ID), map[string]any{"reason": "nope"}},
		{"rename", fmt.Sprintf("/api/v3/admin/threads/%d/rename", teamTh.ID), map[string]any{"subject": "New Name"}},
		{"goal", fmt.Sprintf("/api/v3/admin/threads/%d/goal", teamTh.ID), map[string]any{"goal": "New Goal"}},
		{"goal/confirm", fmt.Sprintf("/api/v3/admin/threads/%d/goal/confirm", teamTh.ID), map[string]any{}},
	} {
		resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, tc.path, tc.body, h.OpHeaders)
		testhttp.MustStatus(t, resp, raw, http.StatusForbidden)
		if code := testhttp.ErrCode(raw); code != "thread_not_operable" {
			t.Fatalf("admin %s code = %q, want thread_not_operable; body=%s", tc.name, code, string(raw))
		}
	}
}

func TestWave3Lot3B_WakeupsWeeklyAndAutoStop(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	aSID, aCode, _ := h.DeclareSession(t, "wk-a")
	bSID, bCode, _ := h.DeclareSession(t, "wk-b")
	tid := h.OpenThread(t, "Wakeups thread", 0, "wk-a@workstation#"+aCode, "wk-b@workstation#"+bCode)

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/wakeups", tid), map[string]any{
		"body":  "Weekly standup",
		"every": "mon,thu",
		"to":    "09:00",
		"times": 4,
	}, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/threads/%d/wakeups", tid), nil, h.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var listOut struct {
		Items []struct {
			Number   int    `json:"number"`
			MaxTimes int    `json:"max_times"`
			Cadence  string `json:"cadence"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &listOut); err != nil {
		t.Fatalf("decode wakeups list: %v", err)
	}
	if len(listOut.Items) != 1 || listOut.Items[0].MaxTimes != 4 {
		t.Fatalf("weekly wakeup max_times = %+v, want 4", listOut.Items)
	}

	if _, err := h.Pool.Exec(ctx, `UPDATE sessions SET ended_at = now(), end_reason = 'detached' WHERE id IN ($1, $2)`, aSID, bSID); err != nil {
		t.Fatalf("end sessions: %v", err)
	}
	if _, err := h.Pool.Exec(ctx, `UPDATE wakeups SET next_fire_at = $2 WHERE thread_id = $1`, tid, h.Clk.Now().Add(-60*1e9)); err != nil {
		t.Fatalf("backdate wakeup: %v", err)
	}

	n, err := h.Worker.RunWakeupsTick(ctx)
	if err != nil {
		t.Fatalf("RunWakeupsTick: %v", err)
	}
	if n != 1 {
		t.Fatalf("RunWakeupsTick effects = %d, want 1", n)
	}

	var state, endReason string
	if err := h.Pool.QueryRow(ctx, `SELECT state, COALESCE(end_reason, '') FROM wakeups WHERE thread_id = $1 AND number = $2`, tid, listOut.Items[0].Number).Scan(&state, &endReason); err != nil {
		t.Fatalf("query wakeup state: %v", err)
	}
	if state != "stopped" || endReason != "missing_recipient" {
		t.Fatalf("wakeup state=%q end_reason=%q, want stopped/missing_recipient", state, endReason)
	}
}
