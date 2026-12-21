package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machineshttp "odea/server/internal/adapters/httpapi/machines"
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
	limit = httpx.QueryInt(r, "limit", 50)
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return stateFilter, limit
}

// loadAdminEnrollments reads the enrollments from UI.ListAdminEnrollments when
// a database pool is configured, or from UI.GetForYou when DB is nil (matching
// the previous no-database fallback).
func (rt *Router) loadAdminEnrollments(ctx context.Context, actor domain.Actor, stateFilter string, limit int, now time.Time) []machineshttp.EnrollmentJSON {
	items := make([]machineshttp.EnrollmentJSON, 0)
	if rt.deps.UI == nil {
		return items
	}
	if rt.deps.DBReady {
		if rows, err := rt.deps.UI.ListAdminEnrollments(ctx, actor, stateFilter, limit); err == nil {
			for _, e := range rows {
				items = append(items, machineshttp.EnrollmentToJSON(e, now))
			}
		}
		return items
	}
	if data, err := rt.deps.UI.GetForYou(ctx, actor); err == nil {
		for _, e := range data.PendingEnrollments {
			if e.ExpiresAt.After(now) && (stateFilter == "all" || e.State == stateFilter) {
				items = append(items, machineshttp.EnrollmentToJSON(e, now))
			}
		}
	}
	return items
}

func (rt *Router) handleAdminListEnrollments(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !actor.CanAdmin() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"Enrollment administration is restricted to the platform administrator.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	now := rt.deps.Clock.Now().UTC()
	stateFilter, limit := adminEnrollmentsWindow(r)
	items := rt.loadAdminEnrollments(r.Context(), actor, stateFilter, limit, now)
	httpx.WriteJSON(w, http.StatusOK, uiEnrollmentsResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}
