package httpx

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestAuthMiddlewareRefusesHandedOverSessionCommands(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	resolve := func(_ context.Context, creds AuthCredentials) (domain.Actor, error) {
		switch creds.SessionRef {
		case "old01":
			return domain.Actor{
				Kind:              domain.ActorSession,
				SessionID:         72,
				SessionCode:       "old01",
				SessionHandedOver: true,
			}, nil
		default:
			return domain.Actor{
				Kind:              domain.ActorSession,
				SessionID:         73,
				SessionCode:       "new01",
				SessionHandedOver: false,
			}, nil
		}
	}
	reached := 0
	next := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		reached++
		writer.WriteHeader(http.StatusOK)
	})
	handler := AuthMiddleware(resolve, logger, func(string) bool { return true })(next)

	send := func(method, path, sessionRef string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-Odea-Token", "machine-token")
		req.Header.Set("X-Odea-Session", sessionRef)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	for _, call := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v3/threads/10/join"},
		{http.MethodPost, "/api/v3/threads/10/messages"},
		{http.MethodPost, "/api/v3/requests/55/status"},
		{http.MethodGet, "/api/v3/threads"},
		{http.MethodDelete, "/api/v3/sessions/73"},
	} {
		rec := send(call.method, call.path, "old01")
		var payload apiv3.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("%s %s: decode body %q: %v", call.method, call.path, rec.Body.String(), err)
		}
		if rec.Code != http.StatusConflict || payload.Error != apiv3.CodeHandoffCompleted {
			t.Fatalf("%s %s: got %d %s, want 409 %s", call.method, call.path, rec.Code, payload.Error, apiv3.CodeHandoffCompleted)
		}
		if !strings.Contains(strings.ToLower(payload.Why), "you handed over, end your turn") {
			t.Fatalf("%s %s: unexpected why %q", call.method, call.path, payload.Why)
		}
	}
	if reached != 0 {
		t.Fatalf("refused calls reached handler %d times, want 0", reached)
	}

	if rec := send(http.MethodDelete, "/api/v3/sessions/72", "old01"); rec.Code != http.StatusOK {
		t.Fatalf("own DELETE /api/v3/sessions/72 got %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := send(http.MethodPost, "/api/v3/threads/10/messages", "new01"); rec.Code != http.StatusOK {
		t.Fatalf("active successor POST got %d %s, want 200", rec.Code, rec.Body.String())
	}
	if reached != 2 {
		t.Fatalf("allowed calls reached handler %d times, want 2", reached)
	}
}
