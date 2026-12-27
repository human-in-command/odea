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
	var payload frontBatchBody
	if err := httpx.DecodeJSON(w, r, &payload, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	accepted := h.deps.Telemetry.RecordFront(payload.Events, now)
	if accepted > 0 {
		h.recordAcceptedFrontLogs(payload.Events, accepted)
	}
	httpx.WriteJSON(w, http.StatusAccepted, telemetryAcceptedResponse{Accepted: accepted})
}

func (h *Handler) recordAcceptedFrontLogs(events []map[string]json.RawMessage, accepted int) {
	logged := 0
	for _, ev := range events {
		if logged >= accepted {
			break
		}
		if ev == nil {
			continue
		}
		kind := httpx.FirstStringField(ev, "kind", "genre", "type")
		step := httpx.FirstStringField(ev, "step", "etape")
		if !domain.ValidateFrontTelemetryEvent(kind, step) {
			continue
		}
		logged++
		h.logSingleFrontEvent(ev, kind, step, accepted)
	}
}

func (h *Handler) logSingleFrontEvent(event map[string]json.RawMessage, kind, step string, accepted int) {
	isJSError := kind == "js_error" || kind == "js_unhandled_rejection"
	if isJSError {
		h.deps.Metrics.IncUIJSError(kind)
	}
	if h.deps.Logger == nil {
		return
	}
	details := httpx.FirstStringField(event, "details", "detail", "message")
	if isJSError {
		details = httpx.TruncateRunes(details, httpx.TelemetryMaxJSErrorLen)
	}
	attrs := []any{
		"kind", kind,
		"view", httpx.FirstStringField(event, "view", "vue"),
		"path", httpx.FirstStringField(event, "path", "chemin", "route", "cible"),
		httpx.FirstRawSlogAttr("duration_ms", event, "duration_ms", "duree_ms", "dureeMs", "ms"),
		"details", details,
		httpx.FirstRawSlogAttr("status", event, "status", "statut"),
		"batch_size", accepted,
	}
	if step != "" {
		attrs = append(attrs, "step", step)
	}
	if isJSError {
		attrs = append(attrs,
			"filename", httpx.FirstStringField(event, "filename"),
			httpx.FirstRawSlogAttr("lineno", event, "lineno"),
			httpx.FirstRawSlogAttr("colno", event, "colno"),
		)
	}
	h.deps.Logger.Info("ui telemetry", attrs...)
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
