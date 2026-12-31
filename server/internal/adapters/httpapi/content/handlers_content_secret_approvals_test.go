package content

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/testhttp"
)

type heldSecretStubStore struct {
	contentports.ThreadScopeRepository
	contentports.SecretShareRepository
	contentports.SecretApprovalRepository
}

func (heldSecretStubStore) GetThreadSummary(context.Context, int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: 7, State: "open"}, nil
}

func (heldSecretStubStore) IsThreadParticipant(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (heldSecretStubStore) GetSecretShareParty(_ context.Context, _, sessionID int64) (domain.SecretShareParty, error) {
	owners := map[int64]int64{55: 7, 61: 9}
	return domain.SecretShareParty{SessionID: sessionID, OwnerUserID: owners[sessionID], Open: true, InThread: true}, nil
}

func (heldSecretStubStore) RecordSecretApproval(_ context.Context, rec domain.SecretRecord, _ domain.SecretEnvelope, _ domain.SecretApproval) (domain.SecretRecord, error) {
	rec.ID = 31
	return rec, nil
}

func TestHeldSecretWakesOnlyItsOwnerScreen(t *testing.T) {
	t.Parallel()
	keys, err := domain.NewEphemeralSecretKeyRing("test")
	if err != nil {
		t.Fatal(err)
	}
	store := heldSecretStubStore{}
	clk := ports.NewFakeClock(requestTestNow)
	bus := &testhttp.RecordingEventBus{}
	handler := &Handler{deps: Deps{Content: contentapp.NewService(requestStubTx{}, contentapp.Stores{
		Threads:         store,
		SecretShares:    store,
		SecretApprovals: store,
	}, nil, clk, keys), Clock: clk, EventBus: bus}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/secrets", handler.handleEntrustSecret)
	request := httptest.NewRequest(http.MethodPost, "/api/v3/threads/7/secrets",
		strings.NewReader(`{"label":"Staging key","value":"held-value-31","recipient_session_ids":[61]}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(context.WithValue(request.Context(), httpx.ActorContextKey{}, domain.Actor{
		Kind: domain.ActorSession, UserID: 7, SessionID: 55, AgentID: 4,
	}))
	recorder := httptest.NewRecorder()

	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body)
	}
	if len(bus.Events) != 1 || bus.Channels[0] != httpx.UIUserEventChannel(7) {
		t.Fatalf("channels = %v, want only the owner of the sender", bus.Channels)
	}
	if event := bus.Events[0]; event.Type != string(domain.LiveTypeSecretApprovalRequested) || string(event.Payload) != `{"thread_id":7}` {
		t.Fatalf("event = %s %s", event.Type, event.Payload)
	}
}
