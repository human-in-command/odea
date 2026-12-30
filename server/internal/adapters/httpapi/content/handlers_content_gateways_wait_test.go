package content

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type waitStubStore struct {
	requestStubStore
	contentports.DocumentRepository
	contentports.DeckReadRepository
	issuerSuspended bool
}

func (s *waitStubStore) GetGatewayByID(ctx context.Context, id int64) (domain.GatewayRecord, error) {
	gw, err := s.requestStubStore.GetGatewayByID(ctx, id)
	gw.IssuerSuspended = s.issuerSuspended
	return gw, err
}

func (s *waitStubStore) ListGatewayMessages(context.Context, int64, *int64, int64, int) ([]contentports.GatewayMessageRow, error) {
	return nil, nil
}

func (s *waitStubStore) ListDocumentHeads(context.Context, int64, bool, int) ([]domain.Document, error) {
	return nil, nil
}

func (s *waitStubStore) ListDecks(context.Context, int64, bool, int) ([]domain.Deck, error) {
	return nil, nil
}

func TestGatewayWaitEndsWhenAccessCloses(t *testing.T) {
	t.Parallel()
	store := &waitStubStore{}
	handler := &Handler{deps: Deps{Content: contentapp.NewService(requestStubTx{}, contentapp.Stores{
		Threads:         store,
		GatewayMessages: store,
		GatewayRuntime:  store,
		Documents:       store,
		Decks:           store,
	}, nil, ports.NewFakeClock(requestTestNow), domain.SecretKeyRing{})}}
	req := httptest.NewRequest(http.MethodGet, "https://odea.example/api/v3/gateway/wait", nil)

	rec := httptest.NewRecorder()
	if handler.pollGatewayWaitOnce(rec, req, requestGuest, 9, false) {
		t.Fatalf("the wait ended while the access was open: %d %s", rec.Code, rec.Body)
	}
	store.issuerSuspended = true
	if !handler.pollGatewayWaitOnce(rec, req, requestGuest, 9, false) {
		t.Fatal("the wait went on after the access closed")
	}
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"gateway_closed"`) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}
