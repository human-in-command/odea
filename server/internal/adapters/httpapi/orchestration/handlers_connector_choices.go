package orchestration

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

type connectorChoicesResponseJSON struct {
	OK           bool              `json:"ok"`
	Version      string            `json:"version"`
	Tools        map[string]string `json:"tools"`
	Roots        map[string]string `json:"roots"`
	ToolAccounts map[string]string `json:"tool_accounts"`
	Repositories map[string]string `json:"repositories"`
	TrustedRoots map[string]string `json:"trusted_roots"`
}

func (h *Handler) handleConnectorChoices(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body machineChoicesBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	cfg, err := h.deps.Orchestration.PutConnectorChoices(r.Context(), actor, orchestrationapp.ConnectorChoicesInput{
		Tools:        body.Tools,
		Roots:        body.Roots,
		ToolAccounts: body.ToolAccounts,
		Repositories: body.Repositories,
		TrustedRoots: body.TrustedRoots,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, connectorChoicesResponseJSON{
		OK:           true,
		Version:      cfg.Version,
		Tools:        cfg.Tools,
		Roots:        cfg.Roots,
		ToolAccounts: cfg.ToolAccounts,
		Repositories: cfg.Repositories,
		TrustedRoots: cfg.TrustedRoots,
	})
}

type toolConnectionSavedJSON struct {
	Tool      string                     `json:"tool"`
	State     domain.ToolConnectionState `json:"state"`
	Since     *string                    `json:"since"`
	ExpiresOn *string                    `json:"expires_on"`
	Reconnect bool                       `json:"reconnect"`
	Reason    *string                    `json:"reason"`
	Source    *string                    `json:"source"`
	Pending   *int                       `json:"pending"`
	UpdatedAt string                     `json:"updated_at"`
}

type putToolConnectionsResponseJSON struct {
	OK              bool                      `json:"ok"`
	ToolConnections []toolConnectionSavedJSON `json:"tool_connections"`
}

func (h *Handler) handleConnectorToolConnections(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body toolConnectionsBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]orchestrationapp.ConnectorToolConnectionInput, 0, len(body.ToolConnections))
	for _, tc := range body.ToolConnections {
		since, err := httpx.ParseOptionalTimestamp(tc.Since, "since")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		expiresOn, err := httpx.ParseOptionalTimestamp(tc.ExpiresOn, "expires_on")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		items = append(items, orchestrationapp.ConnectorToolConnectionInput{
			Tool:      tc.Tool,
			State:     tc.State,
			Since:     since,
			ExpiresOn: expiresOn,
			Reconnect: tc.Reconnect,
			Reason:    tc.Reason,
			Source:    tc.Source,
			Pending:   tc.Pending,
		})
	}
	saved, err := h.deps.Orchestration.PutConnectorToolConnections(r.Context(), actor, items)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := make([]toolConnectionSavedJSON, 0, len(saved))
	for _, tc := range saved {
		out = append(out, toolConnectionSavedJSON{
			Tool:      tc.Tool,
			State:     domain.ToolConnectionState(tc.State),
			Since:     httpx.NullableTimeStr(tc.Since),
			ExpiresOn: httpx.NullableTimeStr(tc.ExpiresOn),
			Reconnect: tc.Reconnect,
			Reason:    httpx.NullableStrPtr(tc.Reason),
			Source:    httpx.NullableStrPtr(tc.Source),
			Pending:   tc.Pending,
			UpdatedAt: tc.UpdatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, putToolConnectionsResponseJSON{OK: true, ToolConnections: out})
}
