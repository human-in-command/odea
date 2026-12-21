package ui

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) handleUIGetTelemetry(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !actor.PlatformAdmin {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			"not_platform_admin",
			"Reading server telemetry is restricted to the platform administrator.",
			"Sign in as a platform administrator.",
		))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.deps.Telemetry.Snapshot(h.deps.Clock.Now().UTC()))
}
