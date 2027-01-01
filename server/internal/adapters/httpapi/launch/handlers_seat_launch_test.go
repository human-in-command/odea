package launch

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

func TestOnlyASignedInOwnerLaunchesIntoASeat(t *testing.T) {
	handler := NewHandler(Deps{Logger: slog.New(slog.DiscardHandler)})
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  int
	}{
		"an agent": {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}, http.StatusForbidden},
		"a guest":  {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, http.StatusForbidden},
		"nobody":   {domain.Actor{}, http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/crews/8/seats/desk/launch", strings.NewReader(`{"machine":"host"}`))
		resp := httptest.NewRecorder()
		handler.handleUILaunchIntoSeat(resp, req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, tc.actor)))
		if resp.Code != tc.want {
			t.Errorf("%s: %d %s", name, resp.Code, resp.Body)
		}
	}
}
