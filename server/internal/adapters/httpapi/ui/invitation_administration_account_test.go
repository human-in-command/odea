package ui

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The route is public, so the route gate does not see the account signed in.
func TestAdministrationAccountCannotAcceptAnInvitationForItself(t *testing.T) {
	t.Parallel()
	h := NewHandler(Deps{
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		UI:     uiapp.NewService(uiapp.Stores{}, nil, "test"),
		ResolveActor: func(context.Context, httpx.AuthCredentials) (domain.Actor, error) {
			return domain.Actor{Kind: domain.ActorOperator, UserID: 3, AccountKind: domain.AccountKindAdministration}, nil
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/invitations/accept", strings.NewReader(`{"code":"x","as_current_user":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Odea-Interface", "1")
	rec := httptest.NewRecorder()
	h.handleUIAcceptInvitation(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(apiv3.CodeAdministrationAccount)) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}
