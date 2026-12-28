package ui

import (
	"context"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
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
func (h *Handler) loadAdminEnrollments(ctx context.Context, actor domain.Actor, stateFilter string, limit int, now time.Time) ([]httpx.EnrollmentJSON, error) {
	items := make([]httpx.EnrollmentJSON, 0)
	if h.deps.UI == nil {
		return items, nil
	}
	if h.deps.DBReady {
		rows, err := h.deps.UI.ListAdminEnrollments(ctx, actor, stateFilter, limit)
		if err != nil {
			return nil, err
		}
		for _, e := range rows {
			items = append(items, httpx.EnrollmentToJSON(e, now))
		}
		return items, nil
	}
	data, err := h.deps.UI.GetForYou(ctx, actor)
	if err != nil {
		return nil, err
	}
	for _, e := range data.PendingEnrollments {
		if e.ExpiresAt.After(now) && (stateFilter == "all" || e.State == stateFilter) {
			items = append(items, httpx.EnrollmentToJSON(e, now))
		}
	}
	return items, nil
}

func (h *Handler) handleAdminListEnrollments(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !actor.CanAdmin() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"Enrollment administration is restricted to the platform administrator.",
			"Authenticate as a platform administrator and retry.",
		))
		return
	}
	now := h.deps.Clock.Now().UTC()
	stateFilter, limit := adminEnrollmentsWindow(r)
	items, err := h.loadAdminEnrollments(r.Context(), actor, stateFilter, limit, now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, EnrollmentsResponse{
		Items:      items,
		Total:      len(items),
		HasMore:    false,
		NextCursor: nil,
	})
}
