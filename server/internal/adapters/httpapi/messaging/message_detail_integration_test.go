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
	"odea/shared/apiv3"
)

func TestGetSingleMessageIntegration(t *testing.T) {
	harness := testserver.SetupW3Harness(t)
	ctx := context.Background()

	_, aCode, _ := harness.DeclareSession(t, "msg-author")
	bSID, bCode, bAgent := harness.DeclareSession(t, "msg-reader")
	_, cCode, _ := harness.DeclareSession(t, "msg-outsider")

	if err := postgres.ConsolidateRetiredColumns(ctx, harness.Pool); err != nil {
		t.Fatalf("consolidate retired columns: %v", err)
	}

	tid := harness.OpenThread(t, "Single message thread", 0,
		"msg-author@workstation#"+aCode,
		"msg-reader@workstation#"+bCode,
	)

	// Post a message and a request addressed to B, then react to the message.
	resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": "Initial message body",
	}, harness.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var firstPost struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &firstPost); err != nil {
		t.Fatalf("decode firstPost: %v", err)
	}
	msgID := firstPost.Message.ID

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content":  "Please review this",
		"reply_to": msgID,
		"request": map[string]any{
			"recipients":  []string{"msg-reader@workstation#" + bCode},
			"options":     []string{"Approve", "Reject"},
			"recommended": 0,
		},
	}, harness.SessionHeaders(aCode))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var reqPost struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &reqPost); err != nil {
		t.Fatalf("decode reqPost: %v", err)
	}
	reqID := reqPost.Message.ID

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, fmt.Sprintf("/api/v3/messages/%d", reqID), nil, harness.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	var detail apiv3.MessageDetailResponse
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatalf("decode MessageDetailResponse: %v", err)
	}
	if detail.ID != reqID || detail.Thread.ID != tid || detail.Thread.Subject != "Single message thread" {
		t.Fatalf("unexpected detail header: %+v", detail)
	}
	if detail.ReplyTo == nil || *detail.ReplyTo != msgID {
		t.Fatalf("reply_to = %v, want %d", detail.ReplyTo, msgID)
	}
	if detail.Request == nil || len(detail.Request.Statuses) != 1 {
		t.Fatalf("unexpected request section: %+v", detail.Request)
	}

	var receiptCount int
	if err := harness.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM thread_receipts WHERE session_id = $1 AND thread_id = $2`, bSID, tid).Scan(&receiptCount); err != nil {
		t.Fatalf("query thread_receipts: %v", err)
	}
	if receiptCount != 0 {
		t.Fatalf("expected zero thread_receipts rows after GET /api/v3/messages/{id}, got %d", receiptCount)
	}
	var statusReceived bool
	if err := harness.Pool.QueryRow(ctx, `SELECT received_at IS NOT NULL FROM request_statuses WHERE message_id = $1 AND agent_id = $2`, reqID, bAgent).Scan(&statusReceived); err != nil {
		t.Fatalf("query request_statuses: %v", err)
	}
	if statusReceived {
		t.Fatal("expected request_statuses.received_at to remain NULL after GET /api/v3/messages/{id}")
	}

	// 2. B reacts to A's first message after zero-receipt checks, then reads it.
	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodPut, fmt.Sprintf("/api/v3/threads/%d/messages/%d/reactions/%%F0%%9F%%91%%8D", tid, msgID), nil, harness.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, fmt.Sprintf("/api/v3/messages/%d", msgID), nil, harness.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var msgDetail apiv3.MessageDetailResponse
	if err := json.Unmarshal(raw, &msgDetail); err != nil {
		t.Fatalf("decode msgDetail: %v", err)
	}
	if len(msgDetail.Reactions) != 1 || msgDetail.Reactions[0].Count != 1 {
		t.Fatalf("reactions = %+v, want 1 group", msgDetail.Reactions)
	}

	// 3. Anti-oracle 404 matrix & actor restrictions.
	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, fmt.Sprintf("/api/v3/messages/%d", msgID), nil, harness.SessionHeaders(cCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)
	if testhttp.ErrCode(raw) != string(apiv3.CodeNotFound) {
		t.Fatalf("outsider err code = %q, want not_found", testhttp.ErrCode(raw))
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/messages/999999999", nil, harness.SessionHeaders(bCode))
	testhttp.MustStatus(t, resp, raw, http.StatusNotFound)
	if testhttp.ErrCode(raw) != string(apiv3.CodeNotFound) {
		t.Fatalf("missing err code = %q, want not_found", testhttp.ErrCode(raw))
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, fmt.Sprintf("/api/v3/messages/%d", msgID), nil, harness.MachHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusForbidden)
	if testhttp.ErrCode(raw) != string(apiv3.CodeSessionRequired) {
		t.Fatalf("machine err code = %q, want session_required", testhttp.ErrCode(raw))
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, fmt.Sprintf("/api/v3/messages/%d", msgID), nil, nil)
	testhttp.MustStatus(t, resp, raw, http.StatusUnauthorized)
}
