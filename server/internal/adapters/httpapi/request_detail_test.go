package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	messagingapp "odea/server/internal/app/messaging"
	messagingports "odea/server/internal/ports/messaging"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type requestDetailStubMsgRepo struct {
	messagingports.RequestDetailRepository
	messagingports.ThreadReadRepository
	messagingports.ThreadIdentityLookupRepository
	rows         map[int64]messagingports.RequestDetailRow
	visible      map[int64]messagingports.VisibleThreadMeta
	readsFrom    int64
	readsFromErr error
	statuses     []messagingports.RequestStatusRaw
}

func (r *requestDetailStubMsgRepo) GetRequestDetailRow(_ context.Context, messageID int64) (messagingports.RequestDetailRow, error) {
	row, ok := r.rows[messageID]
	if !ok {
		return messagingports.RequestDetailRow{}, domain.ErrNotFound
	}
	return row, nil
}

func (r *requestDetailStubMsgRepo) LoadVisibleThread(_ context.Context, threadID, _ int64) (messagingports.VisibleThreadMeta, error) {
	m, ok := r.visible[threadID]
	if !ok {
		return messagingports.VisibleThreadMeta{}, domain.NotFound("not_found", "Thread not found.", "Verify the thread ID.")
	}
	return m, nil
}

func (r *requestDetailStubMsgRepo) GetRequestParticipantReadsFrom(_ context.Context, _, _, _ int64) (int64, error) {
	if r.readsFromErr != nil {
		return 0, r.readsFromErr
	}
	return r.readsFrom, nil
}

func (r *requestDetailStubMsgRepo) ListRequestStatusRows(_ context.Context, _ int64) ([]messagingports.RequestStatusRaw, error) {
	return r.statuses, nil
}

func (r *requestDetailStubMsgRepo) ListAgentIdentityRows(_ context.Context, _ []int64) ([]messagingports.AgentIdentityRaw, error) {
	return nil, nil
}

type requestDetailStubContentRepo struct {
	contentports.ThreadScopeRepository
	threads map[int64]domain.ThreadSummary
	members map[int64]bool
}

func (r *requestDetailStubContentRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	th, ok := r.threads[threadID]
	if !ok {
		return domain.ThreadSummary{}, domain.ErrNotFound
	}
	return th, nil
}

func (r *requestDetailStubContentRepo) IsThreadParticipant(_ context.Context, threadID, _ int64) (bool, error) {
	return r.members[threadID], nil
}

func (r *requestDetailStubContentRepo) HasSessionTeamThreadScope(_ context.Context, _, _, _ int64, _ *int64) (bool, error) {
	return false, nil
}

func TestHandleGetRequestUniform404AndFailClosed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ownerID := int64(2)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	msgRepo := &requestDetailStubMsgRepo{
		rows: map[int64]messagingports.RequestDetailRow{
			55: {ThreadID: 99, ThreadSubject: "Private thread", Content: "Secret question", CreatedAt: now},
			66: {ThreadID: 10, ThreadSubject: "Shared thread", Content: "History-gated question", CreatedAt: now},
		},
		visible: map[int64]messagingports.VisibleThreadMeta{
			10: {ID: 10, Subject: "Shared thread", State: "open"},
		},
		readsFrom: 70,
	}
	contentRepo := &requestDetailStubContentRepo{
		threads: map[int64]domain.ThreadSummary{
			99: {ID: 99, State: "open", Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID},
			10: {ID: 10, State: "open", Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID},
		},
		members: map[int64]bool{10: true},
	}

	rt := &Router{deps: Dependencies{
		Logger: logger,
		Clock:  clk,
		Messaging: messagingapp.NewService(nil, messagingapp.Stores{
			RequestDetail:    msgRepo,
			ThreadRead:       msgRepo,
			ThreadIdentities: msgRepo,
		}, nil, nil, clk),
		Content: contentapp.NewService(nil, contentapp.Stores{Threads: contentRepo}, nil, clk, domain.SecretKeyRing{}),
	}, mux: http.NewServeMux()}
	rt.registerMessagingRoutes()

	callAs := func(actor domain.Actor, msgID string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodGet, "/api/v3/requests/"+msgID, nil)
		req.SetPathValue("message_id", msgID)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		rt.messagingHandler.HandleGetRequest(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "bob"}
	sess := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 7, SessionID: 8}

	// 1. Missing request vs out-of-scope request must produce identical 404 body.
	codeMissing, bodyMissing := callAs(op, "999")
	codeOutOfScope, bodyOutOfScope := callAs(op, "55")
	if codeMissing != http.StatusNotFound || codeOutOfScope != http.StatusNotFound {
		t.Fatalf("expected 404 for missing (%d) and out-of-scope (%d)", codeMissing, codeOutOfScope)
	}
	if bodyMissing["why"] != "Request 999 was not found." || bodyOutOfScope["why"] != "Request 55 was not found." {
		t.Fatalf("expected uniform request-not-found message, got missing=%v outOfScope=%v", bodyMissing, bodyOutOfScope)
	}

	// 2. Request predating reads_from returns uniform 404.
	codePreHistory, bodyPreHistory := callAs(sess, "66")
	if codePreHistory != http.StatusNotFound || bodyPreHistory["why"] != "Request 66 was not found." {
		t.Fatalf("expected uniform 404 for pre-history request, got %d %v", codePreHistory, bodyPreHistory)
	}

	// 3. DB error in GetRequestParticipantReadsFrom must fail closed (500, never 200).
	msgRepo.readsFromErr = errors.New("db failure")
	codeErr, _ := callAs(sess, "66")
	if codeErr != http.StatusInternalServerError {
		t.Fatalf("expected 500 fail-closed on DB error, got %d", codeErr)
	}
}
