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
	"odea/shared/apiv3"
)

// ContentBridge exposes the subset of content operations read by UI views without
// importing httpapi/content or ports/content.
type ContentBridge interface {
	ListHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error)
	ListDeckInboxRows(ctx context.Context, userID int64, threadID *int64, onlyIDs []int64, scope domain.DeckInboxScope) ([]httpx.DeckInboxQueryRow, error)
	LoadDeckToReviewCounts(ctx context.Context, deckIDs []int64) (map[int64]int, error)
	LoadDeckNewsBulk(ctx context.Context, userID int64, deckIDs []int64, selfIDs map[int64]struct{}) (map[int64]httpx.DeckNewsCounts, error)
	ListVisibleDeckThreadsBulk(ctx context.Context, userID int64, deckIDs []int64) (map[int64][]domain.DeckThreadLink, error)
	LoadDeckPreviewsBulk(ctx context.Context, deckIDs []int64) (map[int64]httpx.DeckPreview, error)
	GetDeckBlocks(ctx context.Context, actor domain.Actor, threadID, deckID int64, archived bool) ([]httpx.BlockResponse, bool)
	VersionsReadUnderADraft(ctx context.Context, decks []domain.Deck) (map[int64]domain.Deck, error)
	DeckPreviewOf(blocks []domain.Block) httpx.DeckPreview
	DeckReadings(ctx context.Context, inputs []domain.DeckReadingInput, read map[int64]domain.Deck, now time.Time) (map[int64]domain.DeckReading, error)
}

// FilingDeck describes one deck to file inside ContentActionsBridge.FileDocuments.
type FilingDeck struct {
	DeckID       int64
	ThreadID     int64
	AlreadyFiled bool
	Audience     string
	ThreadState  string
	Archived     bool
	State        string
	Round        int
}

// FilingHooks is what filing needs from the handler: who files, which thread,
// and the wakeups to send once the decks are filed.
type FilingHooks struct {
	LookupActor        func(ctx context.Context, actor domain.Actor) (int64, *int64, string, error)
	LoadThread         func(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error)
	PublishMessage     func(ctx context.Context, threadID, messageID int64)
	WakeHibernated     func(ctx context.Context, threadID int64)
	WakeHibernatedLine func(ctx context.Context, threadID, sessionID int64)
}

// FilingRequest files decks for the operator. Named is the version they had on
// screen, when one deck is filed.
type FilingRequest struct {
	Actor domain.Actor
	Now   time.Time
	Decks []FilingDeck
	Named *int
	Hooks FilingHooks
}

// FileDocumentsResult reports which decks were filed, already filed, and who was told.
type FileDocumentsResult struct {
	Filed   []int64
	Already []int64
	Newer   []int64
	Woken   []string
}

// TakeOutDocumentItem describes one deck to unfile or reset to new.
type TakeOutDocumentItem struct {
	DeckID int64
	State  string
}

// TakeOutDocumentsResult reports which decks were updated or already in the target state.
type TakeOutDocumentsResult struct {
	Done    []int64
	Already []int64
}

// ContentActionsBridge exposes the content mutation and wakeup operations
// invoked by UI action and erase handlers without importing httpapi/content or app/content.
type ContentActionsBridge interface {
	DeleteObject(ctx context.Context, objectKey string) error
	RequireDocumentEditor(ctx context.Context, actor domain.Actor, threadID int64) error
	CollectThreadWakeupChannels(ctx context.Context, threadID int64) []string
	IsDeckVisibleInThread(ctx context.Context, userID, documentID, threadID int64) (bool, error)
	RecordUIDeckVisit(ctx context.Context, userID, documentID int64, hasNews bool, round *int, now time.Time) (bool, error)
	FileDocuments(ctx context.Context, in FilingRequest) (FileDocumentsResult, error)
	TakeOutUIDocuments(ctx context.Context, userID int64, now time.Time, resetToNew bool, items []TakeOutDocumentItem) (TakeOutDocumentsResult, error)
}

// ThreadMeta summarizes thread visibility metadata returned by messaging.
type ThreadMeta struct {
	ID             int64
	Subject        string
	Goal           *string
	State          string
	Scope          string
	OwnerUserID    *int64
	TeamID         *int64
	TeamVisibility string
	Access         string
	CreatedBy      int64
}

// LaunchSessionInput describes a UI-initiated session launch or liaison spawn.
type LaunchSessionInput struct {
	ThreadID               int64
	Machine                string
	Tool                   string
	Repo                   string
	CWD                    string
	Role                   string
	Brief                  string
	Model                  string
	Level                  string
	ToolAccountID          *int64
	Reasoning              string
	Isolation              string
	AvailabilityID         *int64
	ConfirmExhausted       bool
	ConfirmUntestedVersion bool
	ConfirmRunning         bool
}

// LaunchSessionResult summarizes an orchestrated session launch for UI handlers.
type LaunchSessionResult struct {
	ActionID     int64
	ActionType   string
	ActionState  string
	RequestedAt  time.Time
	LaunchResult httpx.LaunchResultJSON
}

// PendingInviteDecideResult summarizes a pending team invite decision.
type PendingInviteDecideResult struct {
	InviteID    int64
	ThreadID    int64
	State       domain.PendingInviteState
	Action      string
	Direction   string
	Participant *httpx.ParticipantJSON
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
	ThumbCache           *httpx.ThumbnailCache
	DBReady              bool
	HasProjects          bool
	HasOrchestration     bool
	HasMessaging         bool
	SSEHeartbeatInterval time.Duration
	// AutoAnswerNotBefore is the worker's earliest automatic departure.
	AutoAnswerNotBefore time.Time
	BinariesDir         string
	PasskeyRPID         string
	PublicURL           string

	UI           *uiapp.Service
	ToolUpdates  toolUpdateRequester
	ActiveMajors activeMajorSetter
	// ChangeSessionRole sets a session's role through the session rule.
	ChangeSessionRole func(ctx context.Context, actor domain.Actor, sessionID int64, role string) (code, sessionRole string, err error)
	Ephemeral         ports.PresenceStore
	EventBus          ports.EventBus
	Reads             *httpx.ReadModel
	Content           ContentBridge
	ContentActions    ContentActionsBridge

	AuthLogout                       func(ctx context.Context, cookieVal string) error
	AuthSessionState                 func(ctx context.Context, cookieVal string) (httpx.AuthSessionState, error)
	BrowserSessionEnded              func(ctx context.Context, cookieVal string) bool
	CheckLoginLock                   func(ctx context.Context, ip, login string) int
	ResolveActor                     func(ctx context.Context, creds httpx.AuthCredentials) (domain.Actor, error)
	PasskeysAvailable                func(r *http.Request) bool
	EffectivePasskeyRPID             func(r *http.Request) string
	ReadOnboardingManifest           func(binariesDir string) (*httpx.OnboardingManifest, error)
	StaticAssetVersion               func() string
	ListStaticStylesheets            func() []string
	ListStaticModules                func() []string
	LoadForYouUnapprovedRepositories func(ctx context.Context, ownerUserID int64) ([]httpx.ForYouUnapprovedRepoJSON, []apiv3.UnreadPart)
	LoadForYouStructureRequests      func(ctx context.Context, ownerUserID int64) ([]httpx.ForYouStructureRequestJSON, []apiv3.UnreadPart)
	ListSessionTakeovers             func(ctx context.Context, userID int64, codes []string) ([]domain.SessionTakeover, error)
	ListSessionShades                func(ctx context.Context, userID int64, codes []string) (map[string]int, error)
	ListWaitingAgreements            func(ctx context.Context, actor domain.Actor) ([]domain.WaitingAgreement, error)
	LoadForYouProjectAlerts          func(ctx context.Context, actor domain.Actor, fallback []uiports.UIProjectAlert) []httpx.ForYouProjectAlertJSON
	ComputeThreadsWorkingState       func(ctx context.Context, userID int64, threadIDs []int64, includeAllOpen bool) map[int64]httpx.ThreadWorkingState
	GetOwnerAccountUsageSummary      func(ctx context.Context, ownerUserID int64, now time.Time) httpx.OwnerAccountUsageSummary
	OpenSessionsByAccount            func(ctx context.Context, ownerUserID int64) (map[int64]int, error)
	GetOwnerKeyUsage                 func(ctx context.Context, ownerUserID int64, accountIDs []int64, since, until time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error)
	GetPlanTokenTotals               func(ctx context.Context, ownerUserID int64, now time.Time) ([]httpx.PlanTokenTotal, time.Time, error)

	NotifyMachineConfigChanged      func(ctx context.Context, machineID int64)
	DecidePendingInvite             func(ctx context.Context, actor domain.Actor, inviteID int64, action, direction string) (PendingInviteDecideResult, error)
	ThreadState                     ThreadStateService
	SetThreadGoal                   func(ctx context.Context, actor domain.Actor, threadID int64, goal string, admin bool) (httpx.ThreadGoalResultResponse, error)
	ConfirmThreadGoal               func(ctx context.Context, actor domain.Actor, threadID int64, admin bool) (httpx.ThreadGoalResultResponse, error)
	LoadVisibleThread               func(ctx context.Context, userID, threadID int64) (ThreadMeta, error)
	WakeHibernatedHandoffsForThread func(ctx context.Context, threadID int64) error
	WakeHibernatedLineOfSession     func(ctx context.Context, threadID, sessionID int64) error
	LaunchSession                   func(ctx context.Context, actor domain.Actor, in LaunchSessionInput) (LaunchSessionResult, error)
	PublishReconnectWake            func(ctx context.Context, machineID int64, live domain.LiveEvent)
	PasteReconnectCode              func(ctx context.Context, actor domain.Actor, streamID, code string) (domain.ReconnectStream, error)
	CancelReconnectStream           func(ctx context.Context, actor domain.Actor, streamID string) (domain.ReconnectStream, error)
	TerminateSession                func(ctx context.Context, actor domain.Actor, sessionID int64, comment string) (domain.Action, error)
	TerminateHibernatedSession      func(ctx context.Context, actor domain.Actor, sessionID int64, comment string) (domain.Action, error)
	RequestHandoff                  func(ctx context.Context, actor domain.Actor, sessionID int64) (domain.Handoff, error)
	SetSessionEffort                func(ctx context.Context, actor domain.Actor, sessionID int64, reasoning string, approvedBy int64) (domain.Action, error)
	LookupDeckActor                 func(ctx context.Context, actor domain.Actor) (int64, *int64, string, error)
	LoadThreadForDeckAction         func(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error)
}

// Handler serves the UI view, ForYou, overview, SSE, and action endpoints.
type Handler struct {
	deps     Deps
	inflight inflightGroup
}

func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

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
