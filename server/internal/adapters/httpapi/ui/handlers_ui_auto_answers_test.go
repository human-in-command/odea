package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestAutoAnswerRoutesRefuseAnAgentAndAGuest(t *testing.T) {
	mux := http.NewServeMux()
	(&Handler{}).registerMessagingRoutes(mux)
	routes := [][2]string{
		{"GET", "/api/v3/ui/auto-answers"},
		{"PUT", "/api/v3/ui/auto-answers"},
		{"POST", "/api/v3/ui/question/9/hold"},
		{"GET", "/api/v3/ui/question/9/correction"},
		{"POST", "/api/v3/ui/question/9/correction"},
	}
	for name, actor := range map[string]domain.Actor{
		"agent": {Kind: domain.ActorSession, UserID: 7, AgentID: 1, SessionID: 2},
		"guest": {Kind: domain.ActorGateway, GatewayID: 5, GatewayThreadID: 3},
	} {
		for _, route := range routes {
			req := httptest.NewRequest(route[0], route[1], strings.NewReader(`{"threshold":"from_80"}`))
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "from_") {
				t.Errorf("%s %s %s: %d %s", name, route[0], route[1], rec.Code, rec.Body.String())
			}
		}
	}
}
