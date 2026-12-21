package ui

import (
	"encoding/json"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// telemetryAcceptedResponse is POST /api/v3/ui/telemetry. All fields are
// always present.
type telemetryAcceptedResponse struct {
	Accepted int `json:"accepted"`
}

func (h *Handler) HandleUITelemetry(w http.ResponseWriter, r *http.Request) {
	if _, err := h.requireUIOperator(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var payload struct {
		Events []map[string]json.RawMessage `json:"events"`
	}
	if err := httpx.DecodeJSON(w, r, &payload, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	accepted := h.deps.Telemetry.RecordFront(payload.Events, now)
	if accepted > 0 {
		for i, ev := range payload.Events {
			if i >= accepted || ev == nil {
				break
			}
			kind := httpx.FirstStringField(ev, "kind", "genre", "type")
			isJSError := kind == "js_error" || kind == "js_unhandled_rejection"
			if isJSError {
				h.deps.Metrics.IncUIJSError(kind)
			}
			if h.deps.Logger != nil {
				details := httpx.FirstStringField(ev, "details", "detail", "message")
				if isJSError {
					details = httpx.TruncateRunes(details, httpx.TelemetryMaxJSErrorLen)
				}
				attrs := []any{
					"kind", kind,
					"view", httpx.FirstStringField(ev, "view", "vue"),
					"path", httpx.FirstStringField(ev, "path", "chemin", "route", "cible"),
					httpx.FirstRawSlogAttr("duration_ms", ev, "duration_ms", "duree_ms", "dureeMs", "ms"),
					"details", details,
					httpx.FirstRawSlogAttr("status", ev, "status", "statut"),
					"batch_size", accepted,
				}
				if isJSError {
					attrs = append(attrs,
						"filename", httpx.FirstStringField(ev, "filename"),
						httpx.FirstRawSlogAttr("lineno", ev, "lineno"),
						httpx.FirstRawSlogAttr("colno", ev, "colno"),
					)
				}
				h.deps.Logger.Info("ui telemetry", attrs...)
			}
		}
	}
	httpx.WriteJSON(w, http.StatusAccepted, telemetryAcceptedResponse{Accepted: accepted})
}

func (h *Handler) handleUIResetTelemetry(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !actor.PlatformAdmin {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			"not_platform_admin",
			"Resetting server telemetry is restricted to the platform administrator.",
			"Sign in as a platform administrator.",
		))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.deps.Telemetry.Reset(h.deps.Clock.Now().UTC()))
}
