package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestAdminSetAccountStateRejectsEveryNonAdmin(t *testing.T) {
	console := adminConsoleHandler()
	for _, tc := range []struct {
		name  string
		actor domain.Actor
		code  string
	}{
		{"agent session", domain.Actor{Kind: domain.ActorSession, AgentID: 9}, "not_operator"},
		{"plain machine", domain.Actor{Kind: domain.ActorMachine, MachineID: 4, UserID: 7}, "not_operator"},
		{"account without platform_admin", domain.Actor{Kind: domain.ActorOperator, UserID: 7}, "not_platform_admin"},
	} {
		request := httptest.NewRequest(http.MethodPut, "/api/v3/admin/users/3/state",
			strings.NewReader(`{"state":"suspended","confirm":true}`))
		request = request.WithContext(context.WithValue(request.Context(), httpx.ActorContextKey{}, tc.actor))
		recorder := httptest.NewRecorder()
		console.handleAdminSetAccountState(recorder, request)
		if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), tc.code) {
			t.Errorf("%s: status = %d, body = %s", tc.name, recorder.Code, recorder.Body.String())
		}
	}
}
