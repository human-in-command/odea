package ui

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
)

func (h *Handler) registerRoutes(mux *http.ServeMux) {
	// Self-documentation is always available for authenticated callers.
	mux.HandleFunc("GET /api/v3/selfdoc", h.handleSelfDoc)
	mux.HandleFunc("GET /api/v3/ui/selfdoc", h.handleSelfDoc)

	// Browser interface session lock state (public read-only check).
	mux.HandleFunc("GET /api/v3/ui/session", h.handleUISession)

	// Sender display preference (inline / large).
	mux.HandleFunc("GET /api/v3/ui/me/display", h.handleGetDisplay)
	mux.HandleFunc("PUT /api/v3/ui/me/display", h.handleSetDisplay)
	mux.HandleFunc("GET /api/v3/me/display", h.handleGetDisplay)
	mux.HandleFunc("PUT /api/v3/me/display", h.handleSetDisplay)

	// Auxiliary UI boot/polling endpoints.
	mux.HandleFunc("GET /api/v3/ui/version", h.handleUIVersion)
	mux.HandleFunc("GET /api/v3/ui/catalog", h.handleUICatalog)
	mux.HandleFunc("GET /api/v3/ui/settings/auto-handoff", h.handleUIAutoHandoffSettings)
	mux.HandleFunc("PUT /api/v3/ui/settings/auto-handoff", h.handleSetUIAutoHandoffSettings)
	mux.HandleFunc("GET /api/v3/admin/enrollments", h.handleAdminListEnrollments)
	mux.HandleFunc("GET /api/v3/ui/documents", h.HandleUIListDocumentsParity)
	mux.HandleFunc("GET /api/v3/ui/documents/{document_id}", h.handleUIGetDocument)
	mux.HandleFunc("GET /api/v3/ui/decks/{deck_id}/thread", h.handleUIDeckThread)
	mux.HandleFunc("GET /api/v3/ui/messages/{message_id}/thread", h.handleUIMessageThread)
	mux.HandleFunc("GET /api/v3/ui/quotas", h.handleUIQuotas)
	mux.HandleFunc("GET /api/v3/ui/quotas/history", h.handleUIQuotasHistory)
	mux.HandleFunc("GET /api/v3/ui/quotas/token-history", h.handleUIQuotasTokenHistory)
	mux.HandleFunc("GET /api/v3/ui/quotas/forecast", h.handleUIQuotasForecast)
	mux.HandleFunc("GET /api/v3/ui/recent", h.handleUIRecent)
	mux.HandleFunc("GET /api/v3/ui/silent-sessions", h.handleUISilentSessions)
	mux.HandleFunc("GET /api/v3/ui/reconnects", h.handleUIReconnects)
	mux.HandleFunc("GET /api/v3/ui/people", h.handleUIPeople)
	mux.HandleFunc("GET /api/v3/ui/organizations/{org_id}", h.handleUIAdministeredOrganization)
	mux.HandleFunc("GET /api/v3/ui/logins", h.handleUILogins)
	mux.HandleFunc("POST /api/v3/ui/logins/{login_id}/seen", h.handleUILoginSeen)
	mux.HandleFunc("GET /api/v3/ui/auth-factors", h.handleUIAuthFactors)
	mux.HandleFunc("GET /api/v3/ui/availabilities", h.handleUIAvailabilities)
	mux.HandleFunc("GET /api/v3/ui/availabilities/{availability_id}/activity", h.HandleUIAvailabilityActivity)
	mux.HandleFunc("GET /api/v3/ui/teams/{team_id}/agents", h.HandleUITeamAgents)
	mux.HandleFunc("GET /api/v3/ui/machines/choices", h.handleUIMachineChoices)
	mux.HandleFunc("GET /api/v3/ui/telemetry", h.handleUIGetTelemetry)
	mux.HandleFunc("POST /api/v3/ui/telemetry", h.HandleUITelemetry)
	mux.HandleFunc("POST /api/v3/ui/telemetry/reset", h.handleUIResetTelemetry)
	mux.HandleFunc("POST /api/v3/ui/logout", h.HandleUILogout)

	// Unified UI SSE stream.
	mux.HandleFunc("GET /api/v3/ui/events", h.HandleUIEvents)

	// Presets, document actions, and forge aliases.
	mux.HandleFunc("GET /api/v3/admin/presets", h.handleAdminListPresets)
	mux.HandleFunc("POST /api/v3/admin/presets", h.handleAdminCreatePreset)
	mux.HandleFunc("PATCH /api/v3/admin/presets/{preset_id}", h.handleAdminPatchPreset)
	mux.HandleFunc("DELETE /api/v3/admin/presets/{preset_id}", h.handleAdminDeletePreset)
	mux.HandleFunc("POST /api/v3/ui/documents/file", h.HandleUIFileDocuments)
	mux.HandleFunc("POST /api/v3/ui/documents/unfile", h.handleUIUnfileDocuments)
	mux.HandleFunc("POST /api/v3/ui/documents/new", h.handleUINewDocuments)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/visit", h.handleUIVisitDeck)
	mux.HandleFunc("GET /api/v3/ui/forge-aliases", h.handleUIForgeAliases)
	mux.HandleFunc("POST /api/v3/ui/forge-aliases", h.handleUICreateForgeAlias)
	mux.HandleFunc("DELETE /api/v3/ui/forge-aliases/{alias_id}", h.handleUIDeleteForgeAlias)

	h.registerActionRoutes(mux)
	h.registerObjectActionRoutes(mux)
	h.registerOrgAndAvailabilityRoutes(mux)

	if h.deps.UI == nil {
		return
	}
	mux.HandleFunc("GET /api/v3/ui/me", h.handleUIMe)
	mux.HandleFunc("GET /api/v3/ui/for-you", h.handleUIForYou)
	mux.HandleFunc("GET /api/v3/ui/for-you/history", h.handleUIForYouHistory)
	mux.HandleFunc("GET /api/v3/ui/overview", h.handleUIOverview)
	mux.HandleFunc("GET /api/v3/ui/network", h.handleUINetwork)
	mux.HandleFunc("GET /api/v3/ui/message-history", h.handleUIMessageHistory)
	mux.HandleFunc("GET /api/v3/ui/activity", h.handleUIActivity)
}

func (h *Handler) handleSelfDoc(w http.ResponseWriter, _ *http.Request) {
	if h.deps.UI != nil {
		httpx.WriteJSON(w, http.StatusOK, h.deps.UI.SelfDoc())
		return
	}
	svc := uiapp.NewService(uiapp.Stores{}, h.deps.Clock, h.deps.Version)
	httpx.WriteJSON(w, http.StatusOK, svc.SelfDoc())
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type DocumentAuthor struct {
	AgentType string  `json:"agent_type"`
	External  bool    `json:"external,omitempty"`
	Handle    *string `json:"handle"`
	Machine   *string `json:"machine"`
	Name      string  `json:"name"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type DocumentDetailResponse struct {
	ArchivedAt    *string                 `json:"archived_at"`
	ArchivedBy    string                  `json:"archived_by"`
	Audience      string                  `json:"audience"`
	Author        DocumentAuthor          `json:"author"`
	Blocks        *[]httpx.BlockResponse  `json:"blocks,omitempty"`
	Content       string                  `json:"content"`
	CreatedAt     string                  `json:"created_at"`
	DeckID        *int64                  `json:"deck_id"`
	ID            int64                   `json:"id"`
	Pinned        bool                    `json:"pinned"`
	PinnedAt      *string                 `json:"pinned_at"`
	PinnedBy      string                  `json:"pinned_by"`
	Refs          *httpx.TextRefsResponse `json:"refs,omitempty"`
	SecretLike    []string                `json:"secret_like"`
	ThreadID      int64                   `json:"thread_id"`
	ThreadSubject string                  `json:"thread_subject"`
	Title         string                  `json:"title"`
	Version       int                     `json:"version"`
}

func (h *Handler) handleUIGetDocument(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}

	row, err := h.deps.UI.GetUIDocument(r.Context(), actor, docID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	aud := "human"
	if row.Audience != nil && *row.Audience != "" {
		aud = *row.Audience
	}
	ver := 1
	if row.Version != nil && *row.Version > 0 {
		ver = *row.Version
	}
	handle := row.Handle
	machine := row.MachineName
	author := DocumentAuthor{
		Handle:    &handle,
		Name:      row.AgentName,
		Machine:   &machine,
		AgentType: row.AgentType,
	}
	if httpx.IsForeignOwner(actor.UserID, row.OwnerUserID) {
		if !httpx.IsHumanAgentType(row.AgentType) {
			author.Handle = nil
		}
		author.Machine = nil
		author.External = true
	}
	out := DocumentDetailResponse{
		ID:            row.ID,
		ThreadID:      row.ThreadID,
		ThreadSubject: row.ThreadSubject,
		DeckID:        row.DeckID,
		Title:         row.Title,
		Content:       row.Content,
		Version:       ver,
		Audience:      aud,
		Pinned:        row.PinnedAt != nil,
		PinnedAt:      httpx.NullableTimeStr(row.PinnedAt),
		PinnedBy:      httpx.DerefStrPtr(row.PinnedBy),
		Author:        author,
		CreatedAt:     row.CreatedAt.UTC().Format(time.RFC3339Nano),
		ArchivedAt:    httpx.NullableTimeStr(row.ArchivedAt),
		ArchivedBy:    httpx.DerefStrPtr(row.ArchivedBy),
		SecretLike:    make([]string, 0),
	}
	if row.DeckID != nil && h.deps.Content != nil {
		if blocks, ok := h.deps.Content.GetDeckBlocks(r.Context(), actor, row.ThreadID, *row.DeckID, httpx.QueryBool(r, "archived")); ok {
			out.Blocks = &blocks
		}
	}
	if refs := h.reads().ResolveTextRefs(r.Context(), actor, row.Content); refs != nil {
		out.Refs = refs
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
