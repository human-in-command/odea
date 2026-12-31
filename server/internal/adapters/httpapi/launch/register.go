package launch

import (
	"context"
	"log/slog"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// LaunchActionInput carries the spawn-action metadata needed to reconstruct
// the welcome launch instruction without importing ports/session.
type LaunchActionInput struct {
	ActionID        int64
	RequesterHandle string
	OriginThreadID  *int64
	Parameters      []byte
}

// Deps groups the dependencies required by the launch HTTP handlers.
type Deps struct {
	Clock   ports.Clock
	Logger  *slog.Logger
	DBReady bool

	Launches *launchapp.Service
	Reads    *httpx.ReadModel

	VerifyThreadLaunchAccess  func(ctx context.Context, actor domain.Actor, threadID int64) error
	RecordRepoApprovalRefusal func(ctx context.Context, actor domain.Actor, machine, tool, cwd string, err error)
	IsNewcomerGuideActive     func(ctx context.Context, actor domain.Actor) bool
	ServedVersionForMachine   func(machineName string) string
	LaunchMachineFacts        func(ctx context.Context, ownerUserID int64) ([]domain.LaunchMachineFacts, error)
}

// Handler serves the launch, termination and connector action HTTP endpoints.
type Handler struct {
	deps Deps
	// terminate replaces the launch service's TerminateSession in tests; nil in production.
	terminate func(ctx context.Context, actor domain.Actor, sessionID int64, reason string) (domain.Action, error)
}

func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Register mounts the launch HTTP routes on mux and returns the Handler.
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
		{"ServedVersionForMachine", deps.ServedVersionForMachine == nil},
		{"LaunchMachineFacts", deps.LaunchMachineFacts == nil},
	} {
		if callback.missing {
			panic("launchhttp.Register: " + callback.name + " is required")
		}
	}
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	if h.deps.Launches == nil {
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

	mux.HandleFunc("GET /api/v3/connector/actions", h.handleConnectorActions)
	mux.HandleFunc("POST /api/v3/connector/actions/{action_id}/result", h.handleConnectorActionResult)

	mux.HandleFunc("POST /api/v3/sessions/{session_id}/terminate", h.handleTerminateSession)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/terminate", h.handleUITerminateSession)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/termination-requests", h.handleRequestSessionTermination)
	mux.HandleFunc("GET /api/v3/ui/session-termination-requests", h.handleListSessionTerminationRequests)
	mux.HandleFunc("POST /api/v3/ui/session-termination-requests/{request_id}/approve", h.handleApproveSessionTermination)
	mux.HandleFunc("POST /api/v3/ui/session-termination-requests/{request_id}/refuse", h.handleRefuseSessionTermination)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/effort", h.handleSetSessionEffort)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/repository-end-check", h.handleRepositoryEndCheck)
	mux.HandleFunc("POST /api/v3/actions/{action_id}/terminate", h.handleTerminateLaunchAction)

	mux.HandleFunc("POST /api/v3/connector/out-of-credit", h.handlePostConnectorOutOfCredit)
	mux.HandleFunc("POST /api/v3/connector/turn-failures", h.handlePostConnectorTurnFailure)
	mux.HandleFunc("POST /api/v3/connector/turn-success", h.handlePostConnectorTurnSuccess)
}
