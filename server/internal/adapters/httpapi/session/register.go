package session

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// DeliverySessionCreditInput carries the session attributes needed to evaluate
// delivery suspension and credit pauses without importing ports/orchestration.
type DeliverySessionCreditInput struct {
	SessionID      int64
	MachineID      int64
	Adapter        string
	AgentType      string
	Model          string
	ToolAccountID  *int64
	InstallationID *int64
}

// Deps groups the dependencies required by the session HTTP handlers.
type Deps struct {
	Clock            ports.Clock
	Location         *time.Location
	Logger           *slog.Logger
	DBReady          bool
	Ephemeral        ports.PresenceStore
	EventBus         ports.EventBus
	HasOrchestration bool

	Sessions *sessionapp.Service
	Reads    *httpx.ReadModel

	PublishSessionTeamUIEventAsync    func(ctx context.Context, sessionIDs []int64, live domain.LiveEvent)
	LaunchInstruction                 func(ctx context.Context, launch sessionports.WelcomeLaunchAction) string
	ResolveSessionPathID              func(ctx context.Context, actor domain.Actor, raw string) (int64, error)
	LoadProjectIndex                  func(ctx context.Context, userID int64) (*domain.ProjectIndex, error)
	LoadSessionSpaces                 func(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart)
	AuthorizeThreadRead               func(ctx context.Context, actor domain.Actor, threadID int64) error
	ListVisibleThreadIDs              func(ctx context.Context, actor domain.Actor) ([]int64, error)
	ListSessionProjectRows            func(ctx context.Context, sessionIDs []int64) ([]httpx.SessionProjectRow, error)
	FilterReadableThreadIDs           func(ctx context.Context, actor domain.Actor, minID int64, threadIDs []int64) (map[int64]bool, error)
	CanSpawnToolOnMachine             func(ctx context.Context, ownerUserID int64) func(machineID int64, agentType string) bool
	VisibleWorkingThreads             func(ctx context.Context, actor domain.Actor) map[string]httpx.WorkingThreadStateJSON
	BuildAutoHandoffPayload           func(ctx context.Context, userID int64) (*httpx.AutoHandoffSettingsResponse, error)
	GetOwnerCreditAndSuspensionStates func(ctx context.Context, ownerUserID int64, inputs []DeliverySessionCreditInput, installations []domain.Installation) (map[int64]domain.DeliverySessionState, error)
	PulseForeignSessionsVisible       func(ctx context.Context, userID int64, sessionIDs []int64, contextMode string) map[int64]bool
	ResolveSessionSpacesForUsage      func(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.SpaceSet
	ComputeUsageSubscriptions         func(ctx context.Context, userID int64, now time.Time) (apiv3.UsageSubscriptionsResponse, error)
}

// Handler serves the session, welcome, pulse, activity, usage, and candidate HTTP endpoints.
type Handler struct {
	deps Deps
}

// NewHandler constructs a Handler for testing or direct mounting.
func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Register mounts the session-domain HTTP routes on mux and returns the Handler.
func Register(mux *http.ServeMux, deps Deps) *Handler {
	h := NewHandler(deps)

	// Capabilities
	mux.HandleFunc("GET /api/v3/capabilities", h.handleCapabilities)
	mux.HandleFunc("GET /api/v3/capabilities.md", h.handleCapabilitiesMarkdown)

	// Sessions and welcome sheets
	mux.HandleFunc("POST /api/v3/sessions", h.handleDeclareSession)
	mux.HandleFunc("GET /api/v3/sessions", h.handleListSessions)
	mux.HandleFunc("GET /api/v3/sessions/me", h.handleGetSessionMe)
	mux.HandleFunc("GET /api/v3/sessions/{session_id}", h.handleGetSession)
	mux.HandleFunc("GET /api/v3/sessions/{session_id}/capabilities", h.handleGetSessionCapabilities)
	mux.HandleFunc("PATCH /api/v3/sessions/{session_id}", h.handlePatchSession)
	mux.HandleFunc("DELETE /api/v3/sessions/{session_id}", h.handleDeleteSession)
	mux.HandleFunc("GET /api/v3/sessions/{session_id}/welcome", h.handleSessionWelcome)
	mux.HandleFunc("GET /api/v3/sessions/{session_id}/served-welcome", h.handleGetServedWelcome)
	mux.HandleFunc("GET /api/v3/connector/sessions", h.handleListConnectorSessions)
	mux.HandleFunc("GET /api/v3/ui/sessions", h.handleUIListSessionsParity)
	if deps.HasOrchestration {
		mux.HandleFunc("GET /api/v3/connector/sessions/{session_id}/welcome", h.handleSessionWelcome)
	}

	// Usage, pulse, activity, and thread candidates
	mux.HandleFunc("GET /api/v3/ui/usage", h.handleUIUsageParity)
	mux.HandleFunc("GET /api/v3/ui/usage/models", h.handleUIUsageModels)
	mux.HandleFunc("GET /api/v3/usage", h.handleUsage)
	mux.HandleFunc("GET /api/v3/usage/subscriptions", h.handleUsageSubscriptions)
	mux.HandleFunc("GET /api/v3/usage/sessions/{id}/minutes", h.handleUsageSessionMinutes)
	mux.HandleFunc("GET /api/v3/pulse", h.handlePulseParity)
	mux.HandleFunc("GET /api/v3/activity", h.handleActivityParity)
	mux.HandleFunc("GET /api/v3/activity/history", h.handleActivityHistoryParity)
	mux.HandleFunc("GET /api/v3/ui/candidates", h.handleUICandidatesParity)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/candidates", h.handleUICandidatesParity)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/team", h.handleUIThreadTeam)

	return h
}

func (h *Handler) requireUIOperator(r *http.Request) (domain.Actor, error) {
	return httpx.RequireUIOperator(r)
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) requireSessionService(w http.ResponseWriter, r *http.Request) bool {
	if h.deps.Sessions != nil {
		return true
	}
	httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
		http.StatusServiceUnavailable,
		apiv3.CodeServiceUnavailable,
		"Session service is not configured.",
		"Retry later or contact the operator.",
	))
	return false
}
