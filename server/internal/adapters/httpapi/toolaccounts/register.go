package toolaccounts

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type Deps struct {
	Clock    ports.Clock
	Logger   *slog.Logger
	DBReady  bool
	Location *time.Location

	ToolAccounts *toolaccountsapp.Service
	Reads        *httpx.ReadModel

	LoadSessionSpaces       func(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart)
	PublishedPublicKey      func() string
	ServedVersionForMachine func(machineName string) string
}

type Handler struct {
	deps Deps
}

func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

func Register(mux *http.ServeMux, deps Deps) *Handler {
	requireCallbacks(deps)
	h := NewHandler(deps)
	h.registerRoutes(mux)
	return h
}

func requireCallbacks(deps Deps) {
	for _, callback := range []struct {
		name    string
		missing bool
	}{
		{"LoadSessionSpaces", deps.LoadSessionSpaces == nil},
		{"PublishedPublicKey", deps.PublishedPublicKey == nil},
		{"ServedVersionForMachine", deps.ServedVersionForMachine == nil},
	} {
		if callback.missing {
			panic("toolaccountshttp.Register: " + callback.name + " is required")
		}
	}
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/connector/catalog", h.handleConnectorCatalog)
	if h.deps.ToolAccounts == nil {
		return
	}

	// Connector config, accounts, credentials and choices.
	mux.HandleFunc("GET /api/v3/connector/config", h.handleConnectorConfig)
	mux.HandleFunc("GET /api/v3/connector/folders", h.handleConnectorFolders)
	mux.HandleFunc("PUT /api/v3/connector/tool-accounts", h.handleConnectorToolAccounts)
	mux.HandleFunc("POST /api/v3/connector/tool-accounts/{account_id}/credential-lease", h.handleConnectorCredentialLease)
	mux.HandleFunc("POST /api/v3/connector/actions/{action_id}/key", h.handleConnectorEntrustedKey)
	mux.HandleFunc("POST /api/v3/tool-accounts/{account_id}/key-entrustments", h.handleAskKeyEntrustment)
	mux.HandleFunc("POST /api/v3/ui/key-entrustments", h.handleScreenKeyEntrustment)
	mux.HandleFunc("POST /api/v3/tool-accounts/{account_id}/setting-requests", h.handleAskSettingChange)
	mux.HandleFunc("POST /api/v3/ui/subscription-requests/{request_id}/approve", h.handleApproveSubscriptionRequest)
	mux.HandleFunc("POST /api/v3/ui/subscription-requests/{request_id}/refuse", h.handleRefuseSubscriptionRequest)
	mux.HandleFunc("PUT /api/v3/connector/tool-connections", h.handleConnectorToolConnections)
	mux.HandleFunc("POST /api/v3/connector/rotation", h.handleConnectorRotation)
	mux.HandleFunc("PUT /api/v3/connector/choices", h.handleConnectorChoices)

	// Connector installations and quotas, and UI arbitration/accounts views.
	mux.HandleFunc("PUT /api/v3/connector/installations", h.handlePutConnectorInstallations)
	mux.HandleFunc("PUT /api/v3/connector/quotas", h.handlePutConnectorQuotas)
	mux.HandleFunc("GET /api/v3/ui/model-selection", h.handleGetUIModelSelection)
	mux.HandleFunc("GET /api/v3/ui/model-selection/panel", h.handleGetUILevelsPanel)
	mux.HandleFunc("PUT /api/v3/ui/model-selection/levels", h.handlePutUIModelSelectionLevels)
	mux.HandleFunc("POST /api/v3/ui/model-selection/hidden-newer-models", h.handlePostUIHiddenNewerModel)
	mux.HandleFunc("GET /api/v3/ui/tool-accounts", h.handleListUIToolAccounts)
}
