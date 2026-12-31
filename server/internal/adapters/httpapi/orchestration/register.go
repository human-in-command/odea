package orchestration

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// LaunchActionInput carries the spawn-action metadata needed to reconstruct
// the welcome launch instruction without importing ports/session.
type LaunchActionInput struct {
	ActionID        int64
	RequesterHandle string
	OriginThreadID  *int64
	Parameters      []byte
}

// Deps groups the dependencies required by the orchestration HTTP handlers.
type Deps struct {
	Clock    ports.Clock
	Logger   *slog.Logger
	DBReady  bool
	Location *time.Location

	Orchestration *orchestrationapp.Service
	Reads         *httpx.ReadModel

	VerifyThreadLaunchAccess       func(ctx context.Context, actor domain.Actor, threadID int64) error
	RecordRepoApprovalRefusal      func(ctx context.Context, actor domain.Actor, machine, tool, repo, cwd string, err error)
	IsNewcomerGuideActive          func(ctx context.Context, actor domain.Actor) bool
	LoadSessionSpaces              func(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart)
	PublishSessionTeamUIEventAsync func(ctx context.Context, sessionIDs []int64, live domain.LiveEvent)
	PublishedPublicKey             func() string
	ServedVersionForMachine        func(machineName string) string
	LaunchMachineFacts             func(ctx context.Context, ownerUserID int64) ([]domain.LaunchMachineFacts, error)
}

// Handler serves the orchestration, connector runtime, launch, and handoff HTTP endpoints.
type Handler struct {
	deps Deps
	// terminate replaces the orchestration service's TerminateSession in tests; nil in production.
	terminate func(ctx context.Context, actor domain.Actor, sessionID int64, reason string) (domain.Action, error)
}

// NewHandler constructs a Handler for testing or direct mounting.
func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Register mounts the orchestration HTTP routes on mux and returns the Handler.
func Register(mux *http.ServeMux, deps Deps) *Handler {
	requireCallbacks(deps)
	h := NewHandler(deps)
	h.registerRoutes(mux)
	return h
}

// requireCallbacks makes a wiring omission fail at startup rather than on a request.
func requireCallbacks(deps Deps) {
	for _, callback := range []struct {
		name    string
		missing bool
	}{
		{"VerifyThreadLaunchAccess", deps.VerifyThreadLaunchAccess == nil},
		{"RecordRepoApprovalRefusal", deps.RecordRepoApprovalRefusal == nil},
		{"IsNewcomerGuideActive", deps.IsNewcomerGuideActive == nil},
		{"LoadSessionSpaces", deps.LoadSessionSpaces == nil},
		{"PublishSessionTeamUIEventAsync", deps.PublishSessionTeamUIEventAsync == nil},
		{"PublishedPublicKey", deps.PublishedPublicKey == nil},
		{"ServedVersionForMachine", deps.ServedVersionForMachine == nil},
		{"LaunchMachineFacts", deps.LaunchMachineFacts == nil},
	} {
		if callback.missing {
			panic("orchestrationhttp.Register: " + callback.name + " is required")
		}
	}
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/connector/catalog", h.handleConnectorCatalog)
	if h.deps.Orchestration == nil {
		return
	}

	// Session launches (existing thread and new thread).
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/sessions", h.handleLaunchThreadSession)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/sessions", h.handleUILaunchThreadSession)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/launch", h.handleLaunchThreadSession)
	mux.HandleFunc("POST /api/v3/sessions/launch", h.handleLaunchNewThreadSession)
	mux.HandleFunc("POST /api/v3/ui/sessions/launch", h.handleUILaunchNewThreadSession)
	mux.HandleFunc("POST /api/v3/sessions/spawn", h.handleLaunchNewThreadSession)
	mux.HandleFunc("POST /api/v3/ui/sessions/spawn", h.handleUILaunchNewThreadSession)
	mux.HandleFunc("GET /api/v3/sessions/spawn/offers", h.handleLaunchOffers)

	// Event-driven connector action delivery, wait loop, config, and results.
	mux.HandleFunc("GET /api/v3/connector/config", h.handleConnectorConfig)
	mux.HandleFunc("GET /api/v3/connector/folders", h.handleConnectorFolders)
	mux.HandleFunc("GET /api/v3/connector/actions", h.handleConnectorActions)
	mux.HandleFunc("POST /api/v3/connector/wait", h.handleConnectorWait)
	mux.HandleFunc("POST /api/v3/connector/actions/{action_id}/result", h.handleConnectorActionResult)
	mux.HandleFunc("PUT /api/v3/connector/sessions/metrics", h.handleConnectorSessionsMetrics)
	mux.HandleFunc("PUT /api/v3/connector/activity", h.handleConnectorActivity)
	mux.HandleFunc("PUT /api/v3/connector/tool-accounts", h.handleConnectorToolAccounts)
	mux.HandleFunc("POST /api/v3/connector/tool-accounts/{account_id}/credential-lease", h.handleConnectorCredentialLease)
	mux.HandleFunc("PUT /api/v3/connector/tool-connections", h.handleConnectorToolConnections)
	mux.HandleFunc("POST /api/v3/connector/rotation", h.handleConnectorRotation)
	mux.HandleFunc("PUT /api/v3/connector/permissions", h.handleConnectorPutPermissions)
	mux.HandleFunc("GET /api/v3/connector/permissions/{id}/answer", h.handleConnectorPermissionAnswer)
	mux.HandleFunc("DELETE /api/v3/connector/permissions/{id}", h.handleConnectorDeletePermission)
	mux.HandleFunc("GET /api/v3/connector/reconnect", h.handleConnectorReconnect)
	mux.HandleFunc("POST /api/v3/connector/reconnect/{id}", h.handleConnectorReconnectStep)
	mux.HandleFunc("POST /api/v3/connector/acks", h.handleConnectorAcks)
	mux.HandleFunc("POST /api/v3/connector/sessions/{session_id}/delivery", h.handleConnectorClaimDelivery)
	mux.HandleFunc("DELETE /api/v3/connector/sessions/{session_id}/delivery", h.handleConnectorReleaseDelivery)
	mux.HandleFunc("POST /api/v3/connector/sessions/{session_id}/pending", h.handleConnectorPending)
	mux.HandleFunc("POST /api/v3/connector/sessions/{session_id}/pending/{line_id}/delivered", h.handleConnectorPendingDelivered)
	mux.HandleFunc("PUT /api/v3/connector/sessions/{session_id}/welcome", h.handlePutServedWelcome)
	mux.HandleFunc("PUT /api/v3/connector/choices", h.handleConnectorChoices)
	mux.HandleFunc("POST /api/v3/ui/permissions/{id}/answer", h.handleDecidePermission)
	mux.HandleFunc("POST /api/v3/ui/reconnect", h.handleStartReconnect)

	// Session termination, effort, handoff-note, repository end-check, delivery, and action termination.
	mux.HandleFunc("POST /api/v3/sessions/me/deliver", h.handleDeliverTask)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/terminate", h.handleTerminateSession)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/terminate", h.handleUITerminateSession)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/termination-requests", h.handleRequestSessionTermination)
	mux.HandleFunc("GET /api/v3/ui/session-termination-requests", h.handleListSessionTerminationRequests)
	mux.HandleFunc("POST /api/v3/ui/session-termination-requests/{request_id}/approve", h.handleApproveSessionTermination)
	mux.HandleFunc("POST /api/v3/ui/session-termination-requests/{request_id}/refuse", h.handleRefuseSessionTermination)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/effort", h.handleSetSessionEffort)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/handoff-note", h.handleDepositHandoffNote)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/repository-end-check", h.handleRepositoryEndCheck)
	mux.HandleFunc("POST /api/v3/actions/{action_id}/terminate", h.handleTerminateLaunchAction)

	// Session handoffs / relays.
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/handoff", h.handleRequestHandoff)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/handoffs", h.handleRequestHandoff)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/handoffs", h.handleUIRequestHandoff)
	mux.HandleFunc("GET /api/v3/ui/handoffs", h.handleListUIHandoffs)
	mux.HandleFunc("GET /api/v3/ui/sessions/handoffs", h.handleListUIHandoffs)
	mux.HandleFunc("POST /api/v3/ui/handoffs/{handoff_id}/seen", h.handleMarkHandoffSeen)

	// Connector installations, quotas, out-of-credit, and UI arbitration/accounts views.
	mux.HandleFunc("PUT /api/v3/connector/installations", h.handlePutConnectorInstallations)
	mux.HandleFunc("PUT /api/v3/connector/quotas", h.handlePutConnectorQuotas)
	mux.HandleFunc("POST /api/v3/connector/out-of-credit", h.handlePostConnectorOutOfCredit)
	mux.HandleFunc("POST /api/v3/connector/turn-failures", h.handlePostConnectorTurnFailure)
	mux.HandleFunc("POST /api/v3/connector/turn-success", h.handlePostConnectorTurnSuccess)
	mux.HandleFunc("GET /api/v3/ui/model-selection", h.handleGetUIModelSelection)
	mux.HandleFunc("GET /api/v3/ui/model-selection/panel", h.handleGetUILevelsPanel)
	mux.HandleFunc("PUT /api/v3/ui/model-selection/levels", h.handlePutUIModelSelectionLevels)
	mux.HandleFunc("POST /api/v3/ui/model-selection/hidden-newer-models", h.handlePostUIHiddenNewerModel)
	mux.HandleFunc("GET /api/v3/ui/tool-accounts", h.handleListUIToolAccounts)
}
