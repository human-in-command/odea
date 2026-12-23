package orchestration

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// Each terminate route reads its own closing-comment field, through its handler: the public
// route reads `reason`, the screens' route reads `comment`. The service receives what the
// handler read, so a handler that reads the other field sends an empty reason and fails here.
func TestTerminateRoutesReadTheirOwnField(t *testing.T) {
	cases := map[string]struct {
		handler func(*Handler, http.ResponseWriter, *http.Request)
		body    string
		want    string
	}{
		"public reason":          {(*Handler).handleTerminateSession, `{"reason":"done"}`, "done"},
		"public ignores comment": {(*Handler).handleTerminateSession, `{"comment":"typed"}`, ""},
		"ui comment":             {(*Handler).handleUITerminateSession, `{"comment":"fin de tâche"}`, "fin de tâche"},
		"ui ignores reason":      {(*Handler).handleUITerminateSession, `{"reason":"done"}`, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var got string
			var sessionID int64
			h := &Handler{deps: Deps{Logger: slog.Default()}}
			h.terminate = func(_ context.Context, _ domain.Actor, sid int64, reason string) (domain.Action, error) {
				got, sessionID = reason, sid
				return domain.Action{}, nil
			}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.SetPathValue("session_id", "42")
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
				domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
			rec := httptest.NewRecorder()
			tc.handler(h, rec, req)
			if rec.Code >= 400 {
				t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
			}
			if sessionID != 42 {
				t.Fatalf("service got session %d, want 42", sessionID)
			}
			if got != tc.want {
				t.Fatalf("service got reason %q, want %q", got, tc.want)
			}
		})
	}
}
