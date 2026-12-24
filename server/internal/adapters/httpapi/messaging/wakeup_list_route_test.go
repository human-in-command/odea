package messaging

import (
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
)

// The stubs below embed their port interface and answer only what the wake-up
// list reads: a personal thread, its wake-ups and the agents they name.

type wakeupListThreads struct {
	messagingports.ThreadQueryRepository
}

func (r *wakeupListThreads) GetThread(context.Context, int64) (domain.Thread, error) {
	owner := int64(7)
	return domain.Thread{ID: 10, Subject: "a thread", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &owner}, nil
}

type wakeupListWakeups struct {
	messagingports.WakeupRepository
}

func (r *wakeupListWakeups) ListWakeups(context.Context, int64, bool) ([]domain.Wakeup, error) {
	return []domain.Wakeup{
		{Number: 1, State: "withdrawn", SetByAgent: 11, SetByName: "a", SetByMachine: "m1", WithdrawnByAgent: 12, WithdrawnByName: "x", WithdrawnByMachine: "m9"},
		{Number: 2, State: "withdrawn", SetByAgent: 12, SetByName: "x", SetByMachine: "m9", WithdrawnByAgent: 11, WithdrawnByName: "a", WithdrawnByMachine: "m1"},
	}, nil
}

type wakeupListIdentities struct{}

func (wakeupListIdentities) ListAgentIdentityRows(context.Context, []int64) ([]httpx.AgentIdentityRaw, error) {
	return []httpx.AgentIdentityRaw{
		{AgentID: 11, Name: "a", Machine: "m1", Handle: "a@m1", AgentType: "claude", OwnerUserID: 7},
		{AgentID: 12, Name: "x", Machine: "m9", Handle: "x@m9", AgentType: "codex", OwnerUserID: 8},
	}, nil
}
func (wakeupListIdentities) ListSessionRuntimeRows(context.Context, []int64) ([]httpx.SessionRuntimeRaw, error) {
	return nil, nil
}
func (wakeupListIdentities) ListSessionListRows(context.Context, []int64) ([]httpx.SessionListRaw, error) {
	return nil, nil
}
func (wakeupListIdentities) ResolvePublicAgentNames(context.Context, []int64, map[int64]int64) map[int64]domain.PublicAgentName {
	return map[int64]domain.PublicAgentName{12: {Name: "Pub"}}
}
func (wakeupListIdentities) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

// The route renders the names of the reader's agent and of another owner's
// agent in the JSON it writes.
func TestListWakeupsRouteNamesAgentsForTheReader(t *testing.T) {
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	svc := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries: &wakeupListThreads{},
		Wakeups:       &wakeupListWakeups{},
	}, nil, nil, clk)
	h := NewHandler(Deps{
		Clock:     clk,
		Messaging: svc,
		Reads:     &httpx.ReadModel{Clock: clk, Messaging: wakeupListIdentities{}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v3/threads/10/wakeups?all=true", nil)
	req.SetPathValue("thread_id", "10")
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
		domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
	rec := httptest.NewRecorder()
	h.handleListWakeups(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []struct {
			SetBy       string `json:"set_by"`
			WithdrawnBy string `json:"withdrawn_by"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Items) != 2 {
		t.Fatalf("items = %d, body = %s", len(payload.Items), rec.Body.String())
	}
	for i, want := range [][2]string{{"a@m1", "Pub"}, {"Pub", "a@m1"}} {
		if got := [2]string{payload.Items[i].SetBy, payload.Items[i].WithdrawnBy}; got != want {
			t.Errorf("item %d: set_by, withdrawn_by = %q, want %q", i, got, want)
		}
	}
}
