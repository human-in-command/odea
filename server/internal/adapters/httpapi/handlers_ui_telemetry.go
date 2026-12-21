package httpapi

import (
	"encoding/json"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// uiTelemetryAcceptedResponse is POST /api/v3/ui/telemetry. All fields are
// always present.
type uiTelemetryAcceptedResponse struct {
	Accepted int `json:"accepted"`
}

func (rt *Router) handleUITelemetry(w http.ResponseWriter, r *http.Request) {
	if _, err := rt.requireUIOperator(r); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var payload struct {
		Events []map[string]json.RawMessage `json:"events"`
	}
	if err := httpx.DecodeJSON(w, r, &payload, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	now := rt.deps.Clock.Now().UTC()
	accepted := rt.telemetry.RecordFront(payload.Events, now)
	if accepted > 0 {
		for i, ev := range payload.Events {
			if i >= accepted || ev == nil {
				break
			}
			kind := httpx.FirstStringField(ev, "kind", "genre", "type")
			isJSError := kind == "js_error" || kind == "js_unhandled_rejection"
			if isJSError {
				rt.deps.Metrics.IncUIJSError(kind)
			}
			if rt.deps.Logger != nil {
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
				rt.deps.Logger.Info("ui telemetry", attrs...)
			}
		}
	}
	httpx.WriteJSON(w, http.StatusAccepted, uiTelemetryAcceptedResponse{Accepted: accepted})
}

func (rt *Router) handleUIResetTelemetry(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !actor.PlatformAdmin {
		httpx.WriteError(w, r, rt.deps.Logger, domain.Forbidden(
			"not_platform_admin",
			"Resetting server telemetry is restricted to the platform administrator.",
			"Sign in as a platform administrator.",
		))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rt.telemetry.Reset(rt.deps.Clock.Now().UTC()))
}
