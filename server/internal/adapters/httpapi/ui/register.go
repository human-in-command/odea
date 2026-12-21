package ui

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

// ContentBridge exposes the subset of content operations read by UI views without
// importing httpapi/content or ports/content.
type ContentBridge interface {
	ListHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error)
	ListDeckInboxRows(ctx context.Context, userID int64, threadID *int64, onlyIDs []int64) ([]httpx.DeckInboxQueryRow, error)
	LoadDeckToReviewCounts(ctx context.Context, deckIDs []int64) (map[int64]int, error)
	LoadDeckNewsBulk(ctx context.Context, userID int64, deckIDs []int64, selfIDs map[int64]struct{}) (map[int64]httpx.DeckNewsCounts, error)
	ListVisibleDeckThreadsBulk(ctx context.Context, userID int64, deckIDs []int64) (map[int64][]domain.DeckThreadLink, error)
	LoadDeckPreviewsBulk(ctx context.Context, deckIDs []int64) (map[int64]httpx.DeckPreview, error)
	GetDeckBlocks(ctx context.Context, actor domain.Actor, threadID, deckID int64, archived bool) ([]httpx.BlockResponse, bool)
}

// Deps groups all services, infrastructure hooks, and cross-domain callbacks
// needed by the UI HTTP handlers.
type Deps struct {
	Version              string
	Clock                ports.Clock
	Location             *time.Location
	Logger               *slog.Logger
	Metrics              *httpx.Metrics
	Telemetry            *httpx.UiTelemetryCollector
	Presence             *httpx.UserPresenceTracker
	DBReady              bool
	HasProjects          bool
	HasOrchestration     bool
	SSEHeartbeatInterval time.Duration
	BinariesDir          string
	PasskeyRPID          string

	UI        *uiapp.Service
	Ephemeral ports.EphemeralStore
	EventBus  ports.EventBus
	Reads     *httpx.ReadModel
	Content   ContentBridge

	AuthLogout                       func(ctx context.Context, cookieVal string) error
	AuthSessionState                 func(ctx context.Context, cookieVal string) (httpx.AuthSessionState, error)
	CheckLoginLock                   func(ctx context.Context, ip, login string) int
	PasskeysAvailable                func(r *http.Request) bool
	EffectivePasskeyRPID             func(r *http.Request) string
	ReadOnboardingManifest           func(binariesDir string) (*httpx.OnboardingManifest, error)
	StaticAssetVersion               func() string
	ListStaticStylesheets            func() []string
	ListStaticModules                func() []string
	LoadForYouUnapprovedRepositories func(ctx context.Context, ownerUserID int64) []httpx.ForYouUnapprovedRepoJSON
	LoadForYouProjectAlerts          func(ctx context.Context, actor domain.Actor, fallback []uiports.UIProjectAlert) []httpx.ForYouProjectAlertJSON
	ComputeThreadsWorkingState       func(ctx context.Context, userID int64, threadIDs []int64, includeAllOpen bool) map[int64]httpx.ThreadWorkingState
	GetOwnerAccountUsageSummary      func(ctx context.Context, ownerUserID int64, now time.Time) httpx.OwnerAccountUsageSummary
	RequestedSessionLevels           func(ctx context.Context, sessionIDs []int64) map[int64]string
}

// Handler serves the UI view, ForYou, overview, SSE, and read endpoints.
type Handler struct {
	deps Deps
}

// NewHandler constructs a Handler for testing or direct mounting.
func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

// Register mounts the UI view HTTP routes on mux and returns the Handler.
func Register(mux *http.ServeMux, deps Deps) *Handler {
	h := NewHandler(deps)
	h.registerRoutes(mux)
	return h
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) requireUIOperator(r *http.Request) (domain.Actor, error) {
	return httpx.RequireUIOperator(r)
}
