package httpapi

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// accountAreaByRoute names the routes outside the work area. A route absent from
// it is work, so a new route is closed to administration accounts until it is
// added here. The /admin/ routes that act on the caller's own machines, threads
// and presets are work too.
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

// serveOpenRoute serves the matched route, unless its area is closed to the
// account signed in.
func (rt *Router) serveOpenRoute(w http.ResponseWriter, r *http.Request, pattern string) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if refusal := actor.AccountKind.AreaRefusal(accountAreaOf(pattern)); refusal != nil {
		httpx.WriteError(w, r, rt.deps.Logger, refusal)
		return
	}
	rt.mux.ServeHTTP(w, r)
}
