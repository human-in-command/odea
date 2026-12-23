package orchestration

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

// Each terminate address reads its own closing-comment field, through the routes as they are
// registered: the public address reads `reason`, the screens' address reads `comment`. The
// service receives what the route read, so a route bound to the other handler, or a handler
// that reads the other field, sends an empty reason and fails here.
func TestTerminateRoutesReadTheirOwnField(t *testing.T) {
	cases := map[string]struct {
		path string
		body string
		want string
	}{
		"public reason":          {"/api/v3/sessions/42/terminate", `{"reason":"done"}`, "done"},
		"public ignores comment": {"/api/v3/sessions/42/terminate", `{"comment":"typed"}`, ""},
		"ui comment":             {"/api/v3/ui/sessions/42/terminate", `{"comment":"fin de tâche"}`, "fin de tâche"},
		"ui ignores reason":      {"/api/v3/ui/sessions/42/terminate", `{"reason":"done"}`, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var got string
			var sessionID int64
			// A non-nil service mounts the terminate routes; its TerminateSession is replaced below.
			h := NewHandler(Deps{Logger: slog.Default(), Orchestration: &orchestrationapp.Service{}})
			h.terminate = func(_ context.Context, _ domain.Actor, sid int64, reason string) (domain.Action, error) {
				got, sessionID = reason, sid
				return domain.Action{}, nil
			}
			mux := http.NewServeMux()
			h.registerRoutes(mux)
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
				domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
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
