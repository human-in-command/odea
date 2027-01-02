package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	launchports "odea/server/internal/ports/launch"
)

type f1StubTxManager struct{}

func (f1StubTxManager) WithinTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

func (f1StubTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type f1StubClock struct {
	now time.Time
}

func (c f1StubClock) Now() time.Time { return c.now }

type f1RecordingBus struct {
	events []ports.Event
}

func (b *f1RecordingBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *f1RecordingBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

type f1StubSessionRepo struct {
	launchports.SessionStore
	sess             domain.SessionDetail
	updatedReasoning string
}

func (r *f1StubSessionRepo) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	if id != r.sess.ID {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return r.sess, nil
}

func (r *f1StubSessionRepo) UpdateSessionReasoning(_ context.Context, _ int64, reasoning string, _ time.Time) error {
	r.updatedReasoning = reasoning
	return nil
}

func (r *f1StubSessionRepo) ReplaceHibernatedEndReason(context.Context, int64, domain.SessionEndReason) error {
	return nil
}

func (r *f1StubSessionRepo) SetSessionTaskContract(context.Context, int64, []byte) error {
	return nil
}

func (r *f1StubSessionRepo) SetSessionPromptCacheTTL(context.Context, int64, string) error {
	return nil
}

func (r *f1StubSessionRepo) SetSessionToolVersionMajor(context.Context, int64, *int64, string) error {
	return nil
}

func (r *f1StubSessionRepo) FindActiveSessionByKey(context.Context, int64, string) (domain.SessionDetail, error) {
	return domain.SessionDetail{}, domain.ErrNotFound
}

func (r *f1StubSessionRepo) CloseSession(context.Context, int64, domain.SessionEndReason, time.Time) (domain.SessionDetail, error) {
	return r.sess, nil
}

func (r *f1StubSessionRepo) PatchSession(context.Context, int64, *string, bool, time.Time) (domain.SessionDetail, error) {
	return r.sess, nil
}

type f1StubOrchRepo struct {
	launchports.LaunchRepository
	created []domain.Action
}

func (r *f1StubOrchRepo) CreateAction(_ context.Context, a domain.Action) (domain.Action, error) {
	a.ID = int64(len(r.created) + 500)
	r.created = append(r.created, a)
	return a, nil
}

func TestHandleUISetSessionEffort_DelegatesToOrchestrationService(t *testing.T) {
	now := time.Date(2026, 12, 3, 14, 0, 0, 0, time.UTC)
	bus := &f1RecordingBus{}
	sessRepo := &f1StubSessionRepo{
		sess: domain.SessionDetail{
			Session: domain.Session{
				ID:         42,
				AgentID:    12,
				SessionKey: "sk-effort-42",
				Adapter:    "claude-code",
			},
			AgentName:   "dev-agent",
			AgentType:   "claude-code",
			MachineID:   6,
			MachineName: "workstation",
			OwnerUserID: 7,
		},
	}
	orchRepo := &f1StubOrchRepo{}
	orchSvc := launchapp.NewService(f1StubTxManager{}, launchapp.Stores{
		Launches:        orchRepo,
		SessionMetadata: sessRepo,
	}, nil, nil, sessRepo, nil, bus, f1StubClock{now: now})

	rt := &Router{
		deps: Dependencies{
			Launches: orchSvc,
			Clock:    f1StubClock{now: now},
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/sessions/42/effort", bytes.NewBufferString(`{"reasoning":"xhigh"}`))
	req.SetPathValue("session_id", "42")
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{
		Kind:      domain.ActorOperator,
		UserID:    7,
		UserLogin: "operator",
	}))

	rec := httptest.NewRecorder()
	rt.ui().HandleUISetSessionEffort(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp["id"] != float64(500) || resp["action_id"] != float64(500) {
		t.Fatalf("expected id/action_id=500, got %v", resp)
	}
	if resp["state"] != domain.ActionStateRequested || resp["session_id"] != float64(42) || resp["reasoning"] != "xhigh" {
		t.Fatalf("unexpected response shape: %v", resp)
	}

	if sessRepo.updatedReasoning != "" {
		t.Fatalf("the effort must wait for the machine's confirmation, got %q", sessRepo.updatedReasoning)
	}

	if len(orchRepo.created) != 1 {
		t.Fatalf("expected 1 action created, got %d", len(orchRepo.created))
	}
	act := orchRepo.created[0]
	if act.Type != domain.ActionTypeSessionEffortSet {
		t.Fatalf("expected action type %q, got %q", domain.ActionTypeSessionEffortSet, act.Type)
	}
	var params map[string]any
	if err := json.Unmarshal(act.Parameters, &params); err != nil {
		t.Fatalf("unmarshal action params: %v", err)
	}
	if params["tool"] != "claude-code" || params["session_key"] != "sk-effort-42" || params["reasoning"] != "xhigh" || params["machine_id"] != float64(6) {
		t.Fatalf("unexpected effort action parameters: %v", params)
	}

	foundActionsWake := false
	foundConnectorWake := false
	for _, ev := range bus.events {
		if ev.Channel == "actions_machine_6" && ev.Type == "action.requested" {
			foundActionsWake = true
		}
		if ev.Channel == "connector_machine_6" && ev.Type == "action.requested" {
			foundConnectorWake = true
		}
	}
	if !foundActionsWake || !foundConnectorWake {
		t.Fatalf("expected machine wake events on actions_machine_6 and connector_machine_6, got %+v", bus.events)
	}
}
