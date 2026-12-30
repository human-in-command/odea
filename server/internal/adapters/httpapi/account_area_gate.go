package httpapi

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// An /admin/ route absent from this list acts on the caller's own work (ADR 0004).
var accountAreaByRoute = map[string]domain.AccountArea{
	"GET /api/v3/admin/overview":             domain.AccountAreaAdministration,
	"GET /api/v3/admin/machines":             domain.AccountAreaAdministration,
	"GET /api/v3/admin/refusals":             domain.AccountAreaAdministration,
	"GET /api/v3/admin/write-refusals":       domain.AccountAreaAdministration,
	"GET /api/v3/admin/telemetry/functional": domain.AccountAreaAdministration,
	"GET /api/v3/admin/feedback":             domain.AccountAreaAdministration,
	"PATCH /api/v3/admin/feedback/{id}":      domain.AccountAreaAdministration,
	"GET /api/v3/ui/telemetry":               domain.AccountAreaAdministration,
	"POST /api/v3/ui/telemetry/reset":        domain.AccountAreaAdministration,

	"GET /api/v3/ui/me":                                   domain.AccountAreaOwnAccount,
	"PATCH /api/v3/ui/account":                            domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/account/code":                        domain.AccountAreaOwnAccount,
	"GET /api/v3/ui/auth-factors":                         domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/auth-factors/alerts/{alert_id}/seen": domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/passkeys/options":                    domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/passkeys/register":                   domain.AccountAreaOwnAccount,
	"PATCH /api/v3/ui/passkeys/{factor_id}":               domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/passkeys/{factor_id}/withdraw":       domain.AccountAreaOwnAccount,
	"GET /api/v3/ui/logins":                               domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/logins/{login_id}/seen":              domain.AccountAreaOwnAccount,

	"GET /api/v3/ui/people":                                                     domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations":                                             domain.AccountAreaOrganizations,
	"PATCH /api/v3/ui/organizations/{org_id}":                                   domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/invitations":                        domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/invitations/{invitation_id}/revoke": domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/teams":                              domain.AccountAreaOrganizations,
	"DELETE /api/v3/ui/organizations/{org_id}/members/{login}":                  domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/accounts/{login}/disable":           domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/accounts/{login}/enable":            domain.AccountAreaOrganizations,
	"DELETE /api/v3/ui/teams/{team_id}":                                         domain.AccountAreaOrganizations,
	"POST /api/v3/ui/teams/{team_id}/members":                                   domain.AccountAreaOrganizations,
	"DELETE /api/v3/ui/teams/{team_id}/members/{login}":                         domain.AccountAreaOrganizations,
}

func accountAreaOf(pattern string) domain.AccountArea {
	if area, listed := accountAreaByRoute[pattern]; listed {
		return area
	}
	return domain.AccountAreaWork
}

func (rt *Router) serveOpenRoute(writer http.ResponseWriter, request *http.Request, pattern string) {
	actor, _ := httpx.ActorFromContext(request.Context())
	if refusal := actor.AccountKind.AreaRefusal(accountAreaOf(pattern)); refusal != nil {
		httpx.WriteError(writer, request, rt.deps.Logger, refusal)
		return
	}
	rt.mux.ServeHTTP(writer, request)
}
