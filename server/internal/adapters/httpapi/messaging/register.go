package messaging

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// Deps groups the dependencies required by the messaging HTTP handlers.
type Deps struct {
	Clock     ports.Clock
	Logger    *slog.Logger
	Location  *time.Location
	DBReady   bool
	Ephemeral ports.PresenceStore

	Messaging *messagingapp.Service
	Conduct   ports.ConductRepository
	Reads     *httpx.ReadModel
	// HasOrchestration tells whether this instance drives agent sessions.
	HasOrchestration bool

	ClaimAgentNews          func(ctx context.Context, actor domain.Actor) ([]domain.AgentNews, error)
	RequestedSessionLevels  func(ctx context.Context, sessionIDs []int64) map[int64]string
	ListOwnedHandoffIDs     func(ctx context.Context, viewerUserID int64, handoffIDs []int64) (map[int64]bool, error)
	GetSessionThreadReceipt func(ctx context.Context, sessionID, threadID int64) (int64, bool)
	ListThreadTeamNames     func(ctx context.Context, threadIDs []int64) (map[int64]string, error)
	LoadVisibleThread       func(ctx context.Context, userID, threadID int64) (domain.ThreadSummary, error)
	LoadThreadForAction     func(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error)
	LookupActionActor       func(ctx context.Context, actor domain.Actor) (int64, *int64, string, error)
	EnsureHumanAgent        func(ctx context.Context, actor domain.Actor) (int64, string, error)
	RequireUIOperator       func(r *http.Request) (domain.Actor, error)
}

type Handler struct {
	deps Deps
}

// NewHandler constructs a Handler for testing or direct mounting.
func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Register mounts the core messaging-domain HTTP routes on mux and returns the Handler.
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
		{"ClaimAgentNews", deps.ClaimAgentNews == nil},
		{"RequestedSessionLevels", deps.RequestedSessionLevels == nil},
		{"ListOwnedHandoffIDs", deps.ListOwnedHandoffIDs == nil},
		{"GetSessionThreadReceipt", deps.GetSessionThreadReceipt == nil},
		{"ListThreadTeamNames", deps.ListThreadTeamNames == nil},
		{"LoadVisibleThread", deps.LoadVisibleThread == nil},
		{"LoadThreadForAction", deps.LoadThreadForAction == nil},
		{"LookupActionActor", deps.LookupActionActor == nil},
		{"EnsureHumanAgent", deps.EnsureHumanAgent == nil},
		{"RequireUIOperator", deps.RequireUIOperator == nil},
	} {
		if callback.missing {
			panic("messaginghttp.Register: " + callback.name + " is required")
		}
	}
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	if h.deps.Messaging == nil {
		return
	}

	// Threads and participants (agent API + UI mirrors).
	for _, prefix := range []string{"/api/v3/threads", "/api/v3/ui/threads"} {
		mux.HandleFunc("GET "+prefix, h.handleListThreads)
		mux.HandleFunc("GET "+prefix+"/{thread_id}", h.handleGetThread)
		mux.HandleFunc("PUT "+prefix+"/{thread_id}/steps", h.handleReplaceThreadSteps)
		mux.HandleFunc("POST "+prefix+"/{thread_id}/join", h.handleJoinThread)
		mux.HandleFunc("POST "+prefix+"/{thread_id}/leave", h.handleLeaveThread)
		mux.HandleFunc("POST "+prefix+"/{thread_id}/close", h.handleCloseThread)
		mux.HandleFunc("POST "+prefix+"/{thread_id}/reopen", h.handleReopenThread)

		// Messages and thread requests.
		mux.HandleFunc("POST "+prefix+"/{thread_id}/messages", h.handlePostMessage)
		mux.HandleFunc("GET "+prefix+"/{thread_id}/messages", h.handleListMessages)
		mux.HandleFunc("GET "+prefix+"/{thread_id}/decisions", h.handleListThreadDecisions)
		mux.HandleFunc("GET "+prefix+"/{thread_id}/requests", h.handleListThreadRequests)

		// Reactions (PUT/DELETE /{reaction}).
		mux.HandleFunc("PUT "+prefix+"/{thread_id}/messages/{message_id}/reactions/{reaction}", h.handlePutReaction)
		mux.HandleFunc("DELETE "+prefix+"/{thread_id}/messages/{message_id}/reactions/{reaction}", h.handleDeleteReaction)

		// Wakeups.
		mux.HandleFunc("POST "+prefix+"/{thread_id}/wakeups", h.handleCreateWakeup)
		mux.HandleFunc("GET "+prefix+"/{thread_id}/wakeups", h.handleListWakeups)
		mux.HandleFunc("DELETE "+prefix+"/{thread_id}/wakeups/{number}", h.handleDeleteWakeup)
	}
	mux.HandleFunc("POST /api/v3/threads", h.handleCreateThread)
	mux.HandleFunc("POST /api/v3/ui/threads", h.handleUICreateThread)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/participants", h.handleInviteParticipant)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/participants", h.handleUIInviteParticipant)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/participants/removal", h.handleRemoveParticipant)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/participants/removal", h.handleUIRemoveParticipant)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/requests", h.handleCreateRequest)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/requests", h.handleUICreateRequest)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/messages/{message_id}/reactions", h.handlePostReaction)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/messages/{message_id}/reactions", h.handleUIPostReaction)

	// Request status transitions, personal request listing, withdrawal, announcement claims, and breadcrumbs.
	mux.HandleFunc("GET /api/v3/messages/{message_id}", h.handleGetMessage)
	mux.HandleFunc("GET /api/v3/me/requests", h.handleListMyRequests)
	mux.HandleFunc("POST /api/v3/requests/{request_id}/status", h.handleUpdateRequestStatus)
	mux.HandleFunc("POST /api/v3/requests/{message_id}/withdraw", h.handleWithdrawRequest)
	mux.HandleFunc("POST /api/v3/requests/{message_id}/take", h.handleTakeAnnouncement)
	mux.HandleFunc("POST /api/v3/requests/{message_id}/release", h.handleReleaseAnnouncement)
	mux.HandleFunc("POST /api/v3/breadcrumbs", h.handleSendBreadcrumb)
}

// RegisterThreadEntryMandateRoutes mounts thread join-request, reject-join, and mandate routes.
func (h *Handler) RegisterThreadEntryMandateRoutes(mux *http.ServeMux) {
	// Thread join-requests, reject-join, and mandate routes (agent API + UI mirrors).
	for _, prefix := range []string{"/api/v3/threads", "/api/v3/ui/threads"} {
		mux.HandleFunc("POST "+prefix+"/{thread_id}/join-requests", h.handleCreateJoinRequest)
		mux.HandleFunc("POST "+prefix+"/{thread_id}/reject-join", h.handleRejectJoinRequest)
		mux.HandleFunc("POST "+prefix+"/{thread_id}/mandate", h.handleTakeThreadMandate)
	}
}
