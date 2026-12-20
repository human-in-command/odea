package httpapi

import (
	"net/http"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// adminEnrollmentsWindow parses the state filter (default "pending") and the
// limit (default 50, clamped to [1, 200]) of the enrollments list.
func adminEnrollmentsWindow(r *http.Request) (stateFilter string, limit int) {
	stateFilter = strings.TrimSpace(r.URL.Query().Get("state"))
	if stateFilter == "" {
		stateFilter = "pending"
	}
	limit = queryInt(r, "limit", 50)
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return stateFilter, limit
}

func (rt *Router) handleAdminListEnrollments(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !actor.CanAdmin() {
		WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"Enrollment administration is restricted to the platform administrator.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	now := rt.deps.Clock.Now().UTC()
	stateFilter, limit := adminEnrollmentsWindow(r)
	items := make([]enrollmentJSON, 0)
	if rt.deps.UI != nil {
		if rows, err := rt.deps.UI.ListAdminEnrollments(r.Context(), actor, stateFilter, limit); err == nil {
			for _, e := range rows {
				items = append(items, enrollmentToJSON(e, now))
			}
		}
	}
	WriteJSON(w, http.StatusOK, uiEnrollmentsResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}
