package messaging

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type httpStepsFakeRepo struct {
	messagingports.ThreadQueryRepository
	messagingports.ThreadWriteRepository
	messagingports.ParticipantReadRepository
	messagingports.MessageWriteRepository
	messagingports.AgentIdentityRepository
	messagingports.UserLookup

	thread       domain.Thread
	participants map[int64]domain.ThreadParticipant
	steps        []domain.ThreadStep
	nextStepID   int64
	nextMsgID    int64
}

func (r *httpStepsFakeRepo) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *httpStepsFakeRepo) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *httpStepsFakeRepo) LockThread(context.Context, int64) error { return nil }
func (r *httpStepsFakeRepo) GetThread(context.Context, int64) (domain.Thread, error) {
	return r.thread, nil
}
func (r *httpStepsFakeRepo) UpdateThreadLastActivity(context.Context, int64, *int64, time.Time) error {
	return nil
}
func (r *httpStepsFakeRepo) FindParticipant(_ context.Context, _ int64, agentID int64, _ *int64) (domain.ThreadParticipant, bool, error) {
	p, ok := r.participants[agentID]
	return p, ok, nil
}
func (r *httpStepsFakeRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return nil, nil
}
func (r *httpStepsFakeRepo) ListThreadSteps(context.Context, int64) ([]domain.ThreadStep, error) {
	out := make([]domain.ThreadStep, len(r.steps))
	copy(out, r.steps)
	return out, nil
}
func (r *httpStepsFakeRepo) ReplaceThreadSteps(_ context.Context, threadID int64, plan domain.ThreadStepsPlan) ([]domain.ThreadStep, error) {
	out := make([]domain.ThreadStep, len(plan.Final))
	copy(out, plan.Final)
	for i := plan.ReinsertFrom; i < len(out); i++ {
		r.nextStepID++
		out[i].ID = r.nextStepID
		out[i].ThreadID = threadID
	}
	r.steps = out
	return out, nil
}
func (r *httpStepsFakeRepo) CreateMessage(_ context.Context, msg domain.Message) (domain.Message, error) {
	r.nextMsgID++
	msg.ID = r.nextMsgID
	return msg, nil
}
func (r *httpStepsFakeRepo) GetAgentHandle(context.Context, int64) (string, error) {
	return "alice-dev@box", nil
}
func (r *httpStepsFakeRepo) EnsureHumanAgent(context.Context, domain.User, time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 5, Name: "alice", AgentType: domain.AgentTypeHuman}, nil
}
func (r *httpStepsFakeRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return domain.User{ID: 1, Login: "alice", DisplayName: "Alice"}, nil
}

func TestHandleReplaceThreadStepsWireAndStaleConflict(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ownerID := int64(1)
	sessID := int64(50)
	repo := &httpStepsFakeRepo{
		thread: domain.Thread{
			ID:          7,
			Subject:     "Steps HTTP",
			Scope:       domain.ThreadScopePersonal,
			OwnerUserID: &ownerID,
			State:       domain.ThreadStateOpen,
			Access:      domain.ThreadAccessFree,
		},
		participants: map[int64]domain.ThreadParticipant{
			20: {ID: 1, ThreadID: 7, AgentID: 20, SessionID: &sessID, Role: "member"},
		},
	}
	svc := messagingapp.NewService(repo, messagingapp.Stores{
		ThreadQueries:    repo,
		ThreadWrites:     repo,
		ParticipantReads: repo,
		ThreadSteps:      repo,
		MessageWrites:    repo,
		AgentIdentity:    repo,
	}, repo, nil, clk)
	handler := NewHandler(Deps{Clock: clk, Messaging: svc})
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 20, SessionID: sessID, AgentName: "alice-dev", MachineName: "box"}

	send := func(payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/v3/threads/7/steps", bytes.NewBufferString(payload))
		req.SetPathValue("thread_id", "7")
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		handler.handleReplaceThreadSteps(rec, req)
		return rec
	}

	rec := send(`{"version":"0","steps":[{"body":"First step","status":"in_progress"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var okResp apiv3.ReplaceThreadStepsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &okResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if okResp.ThreadID != 7 || len(okResp.Steps.Items) != 1 || len(okResp.SystemMessageIDs) != 1 || okResp.Steps.Version == "0" {
		t.Fatalf("unexpected ok response: %+v", okResp)
	}

	staleRec := send(`{"version":"0","steps":[{"body":"Stale write","status":"to_discuss"}]}`)
	if staleRec.Code != http.StatusConflict {
		t.Fatalf("stale status=%d body=%s", staleRec.Code, staleRec.Body.String())
	}
	var errResp apiv3.ErrorResponse
	if err := json.Unmarshal(staleRec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode stale error: %v", err)
	}
	if errResp.Error != apiv3.CodeStaleVersion || errResp.Details["current_version"] != okResp.Steps.Version {
		t.Fatalf("unexpected stale error: %+v", errResp)
	}
	stepsDetail, ok := errResp.Details["steps"].([]any)
	if !ok || len(stepsDetail) != 1 {
		t.Fatalf("stale error missing current steps list: %+v", errResp.Details)
	}

	missingStepsRec := send(`{"version":"` + okResp.Steps.Version + `"}`)
	if missingStepsRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing steps status=%d body=%s", missingStepsRec.Code, missingStepsRec.Body.String())
	}

	clearRec := send(`{"version":"` + okResp.Steps.Version + `","steps":[]}`)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear steps status=%d body=%s", clearRec.Code, clearRec.Body.String())
	}
	var clearResp apiv3.ReplaceThreadStepsResponse
	if err := json.Unmarshal(clearRec.Body.Bytes(), &clearResp); err != nil {
		t.Fatalf("decode clear response: %v", err)
	}
	if clearResp.Steps.Version != "0" || len(clearResp.Steps.Items) != 0 {
		t.Fatalf("unexpected clear response: %+v", clearResp)
	}
}

func TestRenderThreadStepsViewMasksForeignAuthors(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	steps := []domain.ThreadStep{
		{ID: 1, ThreadID: 7, Body: "Own step", Status: domain.ThreadStepStatusDone, AddedAt: now, AddedBy: 11, UpdatedAt: now},
		{ID: 2, ThreadID: 7, Body: "Foreign step", Status: domain.ThreadStepStatusInProgress, AddedAt: now, AddedBy: 12, UpdatedAt: now},
	}
	agents := map[int64]httpx.AgentIdentityRow{
		11: {AgentID: 11, Handle: "alice-dev@box", Name: "alice-dev", Machine: "box", AgentType: "gemini", OwnerUserID: 1},
		12: {AgentID: 12, Handle: "bob-dev@other", Name: "bob-dev", Machine: "other", AgentType: "codex", PublicName: "Bob · Codex", OwnerUserID: 2},
	}
	view := renderThreadStepsView(1, steps, agents, true, now)
	if view.Items[0].AddedBy == nil || *view.Items[0].AddedBy != "alice-dev@box" {
		t.Fatalf("own author = %v, want alice-dev@box", view.Items[0].AddedBy)
	}
	if view.Items[1].AddedBy == nil || *view.Items[1].AddedBy != "Bob · Codex" {
		t.Fatalf("foreign author = %v, want Bob · Codex", view.Items[1].AddedBy)
	}
}
