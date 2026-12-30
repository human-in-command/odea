package content

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// GuestMessageMetaRow carries message author and event metadata used to enrich
// guest gateway views without importing session ports.
type GuestMessageMetaRow struct {
	ID              int64
	Kind            string
	Event           *string
	EventData       []byte
	AgentType       string
	AgentName       string
	UserDisplayName string
}

// Deps groups the dependencies required by the content HTTP handlers.
type Deps struct {
	Clock     ports.Clock
	Logger    *slog.Logger
	DBReady   bool
	Ephemeral ports.RateLimitStore
	EventBus  ports.EventBus
	PublicURL string

	ThumbCache *httpx.ThumbnailCache
	Content    *contentapp.Service
	Reads      *httpx.ReadModel

	LoadVisibleThread          func(ctx context.Context, userID, threadID int64) (domain.ThreadSummary, error)
	EnsureHumanAgent           func(ctx context.Context, actor domain.Actor) (int64, string, error)
	LookupHumanDisplayName     func(ctx context.Context, userID int64) string
	PublishThreadMessageWakeup func(ctx context.Context, threadID, messageID int64, kind string)
	WakeHibernatedThread       func(ctx context.Context, threadID int64)
	WakeHibernatedLine         func(ctx context.Context, threadID, sessionID int64)
	ListGuestMessageMeta       func(ctx context.Context, messageIDs []int64) ([]GuestMessageMetaRow, error)
	LoadDeckReaders            func(ctx context.Context, userID int64, deckIDs []int64) (map[int64]domain.DeckReader, error)
}

type Handler struct {
	deps             Deps
	activateFallback *gatewayActivateLimiter
	guestMu          sync.RWMutex
	guestListening   map[int64]int
	gatewayLoopGuard map[int64]gatewayLoopState
}

// NewHandler constructs a Handler for testing or direct mounting.
func NewHandler(deps Deps) *Handler {
	return &Handler{
		deps:             deps,
		activateFallback: &gatewayActivateLimiter{limits: make(map[string]ports.RateLimitState)},
		guestListening:   make(map[int64]int),
		gatewayLoopGuard: make(map[int64]gatewayLoopState),
	}
}

// Register mounts the content-domain HTTP routes on mux and returns the Handler.
func Register(mux *http.ServeMux, deps Deps) *Handler {
	requireCallbacks(deps)
	h := NewHandler(deps)
	h.registerRoutes(mux)
	h.registerGatewayDocRoutes(mux)
	return h
}

// requireCallbacks makes a wiring omission fail at startup rather than on a request.
func requireCallbacks(deps Deps) {
	for _, callback := range []struct {
		name    string
		missing bool
	}{
		{"LoadVisibleThread", deps.LoadVisibleThread == nil},
		{"EnsureHumanAgent", deps.EnsureHumanAgent == nil},
		{"LookupHumanDisplayName", deps.LookupHumanDisplayName == nil},
		{"PublishThreadMessageWakeup", deps.PublishThreadMessageWakeup == nil},
		{"WakeHibernatedThread", deps.WakeHibernatedThread == nil},
		{"WakeHibernatedLine", deps.WakeHibernatedLine == nil},
		{"ListGuestMessageMeta", deps.ListGuestMessageMeta == nil},
		{"LoadDeckReaders", deps.LoadDeckReaders == nil},
	} {
		if callback.missing {
			panic("contenthttp.Register: " + callback.name + " is required")
		}
	}
}

func (h *Handler) requireDB() error {
	if !h.deps.DBReady {
		return fmt.Errorf("database pool not configured")
	}
	return nil
}

func (h *Handler) reads() *httpx.ReadModel {
	return h.deps.Reads
}

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	if h.deps.Content == nil {
		return
	}
	h.registerDocumentAndAttachmentRoutes(mux)
	h.registerDeckAndBlockRoutes(mux)
	h.registerGatewayAndSecretRoutes(mux)
}

func (h *Handler) registerDocumentAndAttachmentRoutes(mux *http.ServeMux) {
	// Documents
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/documents", h.handleDepositDocument)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/documents", h.handleListDocuments)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/documents/{document_id}", h.handleGetDocument)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/documents/{document_id}/version", h.handleReplaceDocumentVersion)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/documents/{document_id}/archive", h.HandleArchiveDocument)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/documents/{document_id}/restore", h.handleRestoreDocument)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/documents/{document_id}/pin", h.handlePinDocument)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/documents/{document_id}/unpin", h.handleUnpinDocument)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/documents", h.handleListDocuments)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/documents/{document_id}", h.handleGetDocument)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/documents/{document_id}/archive", h.HandleArchiveDocument)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/documents/{document_id}/restore", h.handleRestoreDocument)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/documents/{document_id}/pin", h.handlePinDocument)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/documents/{document_id}/unpin", h.handleUnpinDocument)

	// Attachments (S3/MinIO ObjectStore)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/attachments", h.handleUploadAttachment)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/attachments", h.handleListAttachments)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/attachments/{attachment_id}", h.handleDownloadAttachment)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/token", h.handleAttachmentToken)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/preview", h.handleAttachmentPreview)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/attachments/{attachment_id}/thumbnail", h.handleAttachmentThumbnail)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/attachments", h.handleUIUploadAttachment)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/attachments", h.handleListAttachments)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/attachments/{attachment_id}", h.handleDownloadAttachment)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/attachments/{attachment_id}/token", h.handleAttachmentToken)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/attachments/{attachment_id}/preview", h.handleAttachmentPreview)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/attachments/{attachment_id}/thumbnail", h.handleAttachmentThumbnail)
}

func (h *Handler) registerDeckAndBlockRoutes(mux *http.ServeMux) {
	// Review Decks, Blocks, Verdicts, Remarks, Proposals
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks", h.handleCreateDeck)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/decks", h.handleListDecks)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/decks/{document_id}", h.handleGetDeck)
	mux.HandleFunc("PATCH /api/v3/threads/{thread_id}/decks/{document_id}", h.handleEditDeck)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/decks/{document_id}/remarks", h.handleListDeckRemarks)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/remarks", h.handleAddDeckRemark)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/blocks", h.handleAddBlock)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/files", h.handleDepositDeckFile)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/ready", h.handleSetDeckReady)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/archive", h.handleArchiveDeck)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/restore", h.handleRestoreDeck)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/pin", h.handlePinDeck)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/unpin", h.handleUnpinDeck)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/attach", h.handleAttachDeck)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/decks/{document_id}/detach", h.handleDetachDeck)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/decks/{document_id}/threads", h.handleListDeckThreads)
	mux.HandleFunc("PATCH /api/v3/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}", h.handleSetDeckAttachmentAccessMode)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/blocks/{block_id}/versions", h.handleListBlockVersions)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/status", h.handleSetBlockStatus)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/verdict", h.handleSetBlockStatus)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/remarks", h.handleAddBlockRemark)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/proposals", h.handleCreateBlockProposal)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/blocks/{block_id}/proposals", h.handleListBlockProposals)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/move", h.handleMoveBlock)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/take", h.handleTakePanel)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/release", h.handleReleasePanel)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/archive", h.handleArchiveBlock)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/blocks/{block_id}/restore", h.handleRestoreBlock)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/remarks/{remark_id}/resolve", h.HandleResolveRemark)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/remarks/{remark_id}/reopen", h.handleReopenRemark)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/proposals/{proposal_id}", h.handleGetProposal)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/accept", h.handleAcceptProposal)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/reject", h.handleRejectProposal)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/withdraw", h.handleWithdrawProposal)

	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/decks", h.handleUIListDecks)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/decks/{document_id}", h.handleUIGetDeck)
	mux.HandleFunc("PATCH /api/v3/ui/threads/{thread_id}/decks/{document_id}", h.handleEditDeck)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/decks/{document_id}/remarks", h.handleListDeckRemarks)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/remarks", h.handleUIAddDeckRemark)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/feedback", h.handleUIDeckFeedback)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/sections", h.handleAddDeckSection)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/verdicts", h.handleUIDeckVerdicts)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/files", h.handleUIDepositDeckFile)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/ready", h.handleSetDeckReady)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/archive", h.handleUIArchiveDeck)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/restore", h.handleRestoreDeck)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/pin", h.handlePinDeck)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/unpin", h.handleUnpinDeck)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/attach", h.handleAttachDeck)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/detach", h.handleDetachDeck)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/decks/{document_id}/threads", h.handleListDeckThreads)
	mux.HandleFunc("PATCH /api/v3/ui/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}", h.handleUISetDeckAttachmentAccessMode)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/audience", h.handleSetDeckAudience)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/blocks/{block_id}/versions", h.handleListBlockVersions)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/status", h.handleUISetBlockStatus)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/verdict", h.handleUISetBlockStatus)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/remarks", h.handleUIAddBlockRemark)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/proposals", h.handleUICreateBlockProposal)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/move", h.handleMoveBlock)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/archive", h.handleArchiveBlock)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/restore", h.handleRestoreBlock)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/remarks/{remark_id}/resolve", h.HandleResolveRemark)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/remarks/{remark_id}/reopen", h.handleReopenRemark)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/proposals/{proposal_id}", h.handleGetProposal)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/proposals/{proposal_id}/accept", h.handleAcceptProposal)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/proposals/{proposal_id}/reject", h.handleRejectProposal)
}

func (h *Handler) registerGatewayAndSecretRoutes(mux *http.ServeMux) {
	// Guest Gateways
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/gateways", h.handleCreateGateway)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/gateways", h.handleListGateways)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/gateways/{pid}/revoke", h.handleRevokeGateway)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/gateways/{pid}/extend", h.handleExtendGateway)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/gateways/{pid}/rearm", h.handleRearmGateway)
	mux.HandleFunc("GET /api/v3/ui/gateways", h.handleListManagedGateways)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/gateways", h.handleCreateGateway)
	mux.HandleFunc("POST /api/v3/ui/gateway-proposals/{id}/approve", h.handleApproveGatewayProposal)
	mux.HandleFunc("POST /api/v3/ui/gateway-proposals/{id}/reject", h.handleRejectGatewayProposal)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/gateways", h.handleListGateways)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/gateways/{pid}/revoke", h.handleRevokeGateway)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/gateways/{pid}/extend", h.handleExtendGateway)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/gateways/{pid}/rearm", h.handleRearmGateway)

	mux.HandleFunc("POST /api/v3/gateway/activate", h.handleActivateGateway)
	mux.HandleFunc("GET /api/v3/gateway/me", h.handleGetGatewayMe)
	mux.HandleFunc("GET /api/v3/gateway/thread", h.handleGetGatewayThread)
	mux.HandleFunc("GET /api/v3/gateway/wait", h.handleWaitGateway)
	mux.HandleFunc("POST /api/v3/gateway/messages", h.handlePostGatewayMessage)
	mux.HandleFunc("POST /api/v3/gateway/ask", h.handlePostGatewayAsk)
	mux.HandleFunc("POST /api/v3/gateway/documents", h.handleDepositGatewayDocument)
	mux.HandleFunc("GET /api/v3/gateway/documents/{doc_id}", h.handleGetGatewayDocument)

	// Encrypted Secrets (AEAD AES-256-GCM)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/secrets", h.handleUIEntrustSecret)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/secrets", h.handleEntrustSecret)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/secrets/{secret_id}/claim", h.handleClaimSecret)
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/secrets/{secret_id}", h.handleClaimSecret)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/secrets", h.handleListHumanSecrets)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/secrets/{secret_id}/reveal", h.handleRevealHumanSecret)
	mux.HandleFunc("DELETE /api/v3/ui/threads/{thread_id}/secrets/{secret_id}", h.handleDestroyHumanSecret)
	mux.HandleFunc("POST /api/v3/ui/secret-approvals/{secret_id}/approve", h.handleApproveSecretShare)
	mux.HandleFunc("POST /api/v3/ui/secret-approvals/{secret_id}/refuse", h.handleRefuseSecretShare)
}
