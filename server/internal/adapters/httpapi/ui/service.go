package ui

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// EnsureUIService verifies that the UI application service is configured and
// writes a 503 refusal otherwise.
func (h *Handler) EnsureUIService(w http.ResponseWriter, r *http.Request) bool {
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"UI service is unavailable.",
			"Retry when the database is available.",
		))
		return false
	}
	return true
}
