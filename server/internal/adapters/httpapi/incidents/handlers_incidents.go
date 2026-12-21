package incidents

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	incidentsapp "odea/server/internal/app/incidents"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type handler struct {
	svc    *incidentsapp.Service
	clock  ports.Clock
	logger *slog.Logger
}

// Register mounts the connector and UI incident endpoints on mux.
func Register(mux *http.ServeMux, svc *incidentsapp.Service, clk ports.Clock, logger *slog.Logger) {
	if svc == nil {
		return
	}
	if clk == nil {
		clk = ports.RealClock{}
	}
	h := &handler{
		svc:    svc,
		clock:  clk,
		logger: logger,
	}
	mux.HandleFunc("POST /api/v3/connector/incidents", h.handlePostConnectorIncidents)
	mux.HandleFunc("GET /api/v3/connector/incidents", h.handleListConnectorIncidents)
	mux.HandleFunc("GET /api/v3/ui/incidents", h.handleListUIIncidents)
}

type incidentPayload struct {
	Kind        string          `json:"kind"`
	Severity    string          `json:"severity"`
	SessionCode string          `json:"session_code"`
	Agent       string          `json:"agent"`
	Machine     string          `json:"machine"`
	Tool        string          `json:"tool"`
	Message     string          `json:"message"`
	Details     json.RawMessage `json:"details"`
	OccurredAt  string          `json:"occurred_at"`
}

func (p incidentPayload) toDomain() (domain.ConnectorIncident, error) {
	var occurredAt time.Time
	if raw := strings.TrimSpace(p.OccurredAt); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
			if err != nil {
				return domain.ConnectorIncident{}, domain.NewRefusal(
					http.StatusBadRequest,
					apiv3.CodeInvalidField,
					"Invalid occurred_at timestamp format.",
					"Use an RFC3339 timestamp such as 2026-12-07T12:00:00Z.",
				)
			}
		}
		occurredAt = t.UTC()
	}
	return domain.ConnectorIncident{
		Kind:        domain.IncidentKind(p.Kind),
		Severity:    p.Severity,
		SessionCode: p.SessionCode,
		Agent:       p.Agent,
		Machine:     p.Machine,
		Tool:        p.Tool,
		Message:     p.Message,
		Details:     p.Details,
		OccurredAt:  occurredAt,
	}, nil
}

type incidentsAcceptedJSON struct {
	Accepted  int                        `json:"accepted"`
	Incidents []domain.ConnectorIncident `json:"incidents"`
}

type incidentsListJSON struct {
	Incidents []domain.ConnectorIncident `json:"incidents"`
}

func (h *handler) handlePostConnectorIncidents(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.logger)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, httpx.DefaultMaxJSONBytes+1))
	if err != nil {
		httpx.WriteError(w, r, h.logger, domain.NewRefusal(
			http.StatusBadRequest,
			apiv3.CodeInvalidField,
			"Failed to read request body.",
			"Send a valid UTF-8 JSON payload.",
		))
		return
	}
	if int64(len(body)) > httpx.DefaultMaxJSONBytes {
		httpx.WriteError(w, r, h.logger, domain.NewRefusal(
			http.StatusRequestEntityTooLarge,
			apiv3.CodeInvalidField,
			"Incident payload exceeds the maximum allowed size.",
			"Split large incident batches into smaller requests.",
		))
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		httpx.WriteError(w, r, h.logger, domain.NewRefusal(
			http.StatusBadRequest,
			apiv3.CodeInvalidField,
			"Expected a JSON object or {\"incidents\": [...]} envelope.",
			"Provide either a single incident object or an incidents array.",
		))
		return
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		httpx.WriteError(w, r, h.logger, domain.NewRefusal(
			http.StatusBadRequest,
			apiv3.CodeInvalidField,
			"Malformed JSON payload.",
			"Fix JSON syntax and retry.",
		))
		return
	}

	var rawItems []incidentPayload
	if batchRaw, hasBatch := envelope["incidents"]; hasBatch {
		if err := json.Unmarshal(batchRaw, &rawItems); err != nil {
			httpx.WriteError(w, r, h.logger, domain.NewRefusal(
				http.StatusBadRequest,
				apiv3.CodeInvalidField,
				"Field 'incidents' must be a JSON array of incident objects.",
				"Pass an array of incident objects under 'incidents'.",
			))
			return
		}
	} else {
		var single incidentPayload
		if err := json.Unmarshal(trimmed, &single); err != nil {
			httpx.WriteError(w, r, h.logger, domain.NewRefusal(
				http.StatusBadRequest,
				apiv3.CodeInvalidField,
				"Malformed incident object.",
				"Provide valid fields for the incident object.",
			))
			return
		}
		if strings.TrimSpace(single.Kind) == "" && strings.TrimSpace(single.Message) == "" {
			httpx.WriteError(w, r, h.logger, domain.NewRefusal(
				http.StatusBadRequest,
				apiv3.CodeInvalidField,
				"Incident must include at least 'kind' or 'message'.",
				"Include a non-empty 'kind' and 'message' field.",
			))
			return
		}
		rawItems = []incidentPayload{single}
	}

	inputs := make([]domain.ConnectorIncident, 0, len(rawItems))
	for _, item := range rawItems {
		inc, err := item.toDomain()
		if err != nil {
			httpx.WriteError(w, r, h.logger, err)
			return
		}
		inputs = append(inputs, inc)
	}

	saved, err := h.svc.Ingest(r.Context(), actor, inputs)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, incidentsAcceptedJSON{
		Accepted:  len(saved),
		Incidents: saved,
	})
}

func (h *handler) handleListConnectorIncidents(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || (actor.MachineName == "" && actor.Kind != domain.ActorOperator) {
		httpx.WriteError(w, r, h.logger, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Machine or operator authentication is required to read connector incidents.",
			"Authenticate with X-Odea-Token or an interface session.",
		))
		return
	}
	h.serveListIncidents(w, r, actor)
}

func (h *handler) handleListUIIncidents(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind != domain.ActorOperator {
		httpx.WriteError(w, r, h.logger, domain.Forbidden(
			apiv3.CodeAccessDenied,
			"Operator UI authentication is required for this endpoint.",
			"Sign in through the web interface and include X-Odea-Interface: 1.",
		))
		return
	}
	h.serveListIncidents(w, r, actor)
}

func (h *handler) serveListIncidents(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
	q := r.URL.Query()
	filter := domain.IncidentFilter{
		Kind:        strings.TrimSpace(q.Get("kind")),
		Severity:    strings.TrimSpace(q.Get("severity")),
		SessionCode: strings.TrimSpace(q.Get("session_code")),
	}
	if !actor.CanAdmin() {
		ownerID := actor.UserID
		filter.OwnerUserID = &ownerID
	}

	if rawSince := strings.TrimSpace(q.Get("since")); rawSince != "" {
		parsedSince, err := parseSinceParam(rawSince, h.clock.Now().UTC())
		if err != nil {
			httpx.WriteError(w, r, h.logger, err)
			return
		}
		filter.Since = &parsedSince
	}

	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 {
			httpx.WriteError(w, r, h.logger, domain.NewRefusal(
				http.StatusBadRequest,
				apiv3.CodeInvalidField,
				"Query parameter 'limit' must be a positive integer.",
				"Pass a positive integer between 1 and 200.",
			))
			return
		}
		filter.Limit = n
	}

	list, err := h.svc.List(r.Context(), filter)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	if list == nil {
		list = []domain.ConnectorIncident{}
	}
	httpx.WriteJSON(w, http.StatusOK, incidentsListJSON{
		Incidents: list,
	})
}

func parseSinceParam(raw string, now time.Time) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if mins, err := strconv.Atoi(raw); err == nil && mins >= 0 {
		return now.Add(-time.Duration(mins) * time.Minute), nil
	}
	if dur, err := time.ParseDuration(raw); err == nil && dur >= 0 {
		return now.Add(-dur), nil
	}
	return time.Time{}, domain.NewRefusal(
		http.StatusBadRequest,
		apiv3.CodeInvalidField,
		"Invalid 'since' query parameter.",
		"Use an RFC3339 timestamp, a Go duration (e.g. 15m), or relative minutes (e.g. 30).",
	)
}
