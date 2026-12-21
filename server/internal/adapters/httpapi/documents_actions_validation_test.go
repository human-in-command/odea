package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"odea/server/internal/domain"
)

func TestUIFileDocumentsEmptyIDsValidation(t *testing.T) {
	rt := &Router{deps: Dependencies{}}
	operatorActor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	req := withActor(httptest.NewRequest(http.MethodPost, "/api/v3/ui/documents/file", bytes.NewBufferString(`{"ids":[]}`)), operatorActor)
	rec := httptest.NewRecorder()
	rt.ui().HandleUIFileDocuments(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty ids status = %d, want 422", rec.Code)
	}
}
