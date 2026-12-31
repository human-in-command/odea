package httpx

import (
	"maps"

	"odea/server/internal/domain"
)

var accountAreaByRoute = map[string]domain.AccountArea{
	"GET /api/v3/admin/overview":                                domain.AccountAreaAdministration,
	"GET /api/v3/admin/journal":                                 domain.AccountAreaAdministration,
	"PUT /api/v3/admin/users/{user_id}/state":                   domain.AccountAreaAdministration,
	"GET /api/v3/admin/access-links":                            domain.AccountAreaAdministration,
	"POST /api/v3/admin/users/{user_id}/access-link":            domain.AccountAreaAdministration,
	"POST /api/v3/admin/access-links/{link_id}/revoke":          domain.AccountAreaAdministration,
	"POST /api/v3/admin/administration-accounts":                domain.AccountAreaAdministration,
	"POST /api/v3/admin/users/{user_id}/administrator/withdraw": domain.AccountAreaAdministration,
	"GET /api/v3/admin/machines":                                domain.AccountAreaAdministration,
	"GET /api/v3/admin/refusals":                                domain.AccountAreaAdministration,
	"GET /api/v3/admin/write-refusals":                          domain.AccountAreaAdministration,
	"GET /api/v3/admin/telemetry/functional":                    domain.AccountAreaAdministration,
	"GET /api/v3/admin/feedback":                                domain.AccountAreaAdministration,
	"PATCH /api/v3/admin/feedback/{id}":                         domain.AccountAreaAdministration,
	"GET /api/v3/ui/telemetry":                                  domain.AccountAreaAdministration,
	"POST /api/v3/ui/telemetry/reset":                           domain.AccountAreaAdministration,

	"GET /api/v3/ui/me":                                   domain.AccountAreaOwnAccount,
	"PATCH /api/v3/ui/account":                            domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/account/code":                        domain.AccountAreaOwnAccount,
	"GET /api/v3/ui/account/browsers":                     domain.AccountAreaOwnAccount,
	"DELETE /api/v3/ui/account/browsers/{browser_id}":     domain.AccountAreaOwnAccount,
	"POST /api/v3/ui/account/browsers/sign-out-others":    domain.AccountAreaOwnAccount,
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
	"GET /api/v3/ui/organizations/{org_id}":                                     domain.AccountAreaOrganizations,
	"PATCH /api/v3/ui/organizations/{org_id}":                                   domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/invitations":                        domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/invitations/{invitation_id}/revoke": domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/teams":                              domain.AccountAreaOrganizations,
	"DELETE /api/v3/ui/organizations/{org_id}/members/{login}":                  domain.AccountAreaOrganizations,
	"PATCH /api/v3/ui/organizations/{org_id}/members/{login}":                   domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/accounts/{login}/disable":           domain.AccountAreaOrganizations,
	"POST /api/v3/ui/organizations/{org_id}/accounts/{login}/enable":            domain.AccountAreaOrganizations,
	"DELETE /api/v3/ui/teams/{team_id}":                                         domain.AccountAreaOrganizations,
	"POST /api/v3/ui/teams/{team_id}/members":                                   domain.AccountAreaOrganizations,
	"DELETE /api/v3/ui/teams/{team_id}/members/{login}":                         domain.AccountAreaOrganizations,
}

func AccountAreaOf(pattern string) domain.AccountArea {
	if area, listed := accountAreaByRoute[pattern]; listed {
		return area
	}
	return domain.AccountAreaWork
}

func AccountAreaByRoute() map[string]domain.AccountArea {
	return maps.Clone(accountAreaByRoute)
}
