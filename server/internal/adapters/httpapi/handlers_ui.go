package httpapi

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) registerUIRoutes() {
	// Self-documentation is always available for authenticated callers.
	rt.mux.HandleFunc("GET /api/v3/selfdoc", rt.handleSelfDoc)
	rt.mux.HandleFunc("GET /api/v3/ui/selfdoc", rt.handleSelfDoc)

	// Browser interface session lock state (public read-only check).
	rt.mux.HandleFunc("GET /api/v3/ui/session", rt.handleUISession)

	// Sender display preference (inline / large).
	rt.mux.HandleFunc("GET /api/v3/ui/me/display", rt.handleGetDisplay)
	rt.mux.HandleFunc("PUT /api/v3/ui/me/display", rt.handleSetDisplay)
	rt.mux.HandleFunc("GET /api/v3/me/display", rt.handleGetDisplay)
	rt.mux.HandleFunc("PUT /api/v3/me/display", rt.handleSetDisplay)

	// Auxiliary UI boot/polling endpoints.
	rt.mux.HandleFunc("GET /api/v3/ui/version", rt.handleUIVersion)
	rt.mux.HandleFunc("GET /api/v3/ui/settings/auto-handoff", rt.handleUIAutoHandoffSettings)
	rt.mux.HandleFunc("PUT /api/v3/ui/settings/auto-handoff", rt.handleSetUIAutoHandoffSettings)
	rt.mux.HandleFunc("GET /api/v3/admin/enrollments", rt.handleAdminListEnrollments)
	// Cloisonned /admin console overview (strictly sealed to the platform admin).
	rt.mux.HandleFunc("GET /api/v3/admin/overview", rt.handleAdminConsoleOverview)
	rt.mux.HandleFunc("GET /api/v3/admin/presets", rt.handleAdminListPresets)
	rt.mux.HandleFunc("POST /api/v3/admin/presets", rt.handleAdminCreatePreset)
	rt.mux.HandleFunc("PATCH /api/v3/admin/presets/{preset_id}", rt.handleAdminPatchPreset)
	rt.mux.HandleFunc("DELETE /api/v3/admin/presets/{preset_id}", rt.handleAdminDeletePreset)
	rt.mux.HandleFunc("GET /api/v3/ui/documents", rt.handleUIListDocumentsParity)
	rt.mux.HandleFunc("POST /api/v3/ui/documents/file", rt.handleUIFileDocuments)
	rt.mux.HandleFunc("POST /api/v3/ui/documents/unfile", rt.handleUIUnfileDocuments)
	rt.mux.HandleFunc("POST /api/v3/ui/documents/new", rt.handleUINewDocuments)
	rt.mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/visit", rt.handleUIVisitDeck)
	rt.mux.HandleFunc("GET /api/v3/ui/documents/{document_id}", rt.handleUIGetDocument)
	rt.mux.HandleFunc("GET /api/v3/ui/decks/{deck_id}/thread", rt.handleUIDeckThread)
	rt.mux.HandleFunc("GET /api/v3/ui/messages/{message_id}/thread", rt.handleUIMessageThread)
	rt.mux.HandleFunc("GET /api/v3/ui/quotas", rt.handleUIQuotas)
	rt.mux.HandleFunc("GET /api/v3/ui/quotas/history", rt.handleUIQuotasHistory)
	rt.mux.HandleFunc("GET /api/v3/ui/quotas/forecast", rt.handleUIQuotasForecast)
	rt.mux.HandleFunc("GET /api/v3/ui/usage", rt.handleUIUsageParity)
	rt.mux.HandleFunc("GET /api/v3/usage", rt.handleUsage)
	rt.mux.HandleFunc("GET /api/v3/usage/sessions/{id}/minutes", rt.handleUsageSessionMinutes)
	rt.mux.HandleFunc("GET /api/v3/ui/recent", rt.handleUIRecent)
	rt.mux.HandleFunc("GET /api/v3/ui/silent-sessions", rt.handleUISilentSessions)
	rt.mux.HandleFunc("GET /api/v3/ui/reconnects", rt.handleUIReconnects)
	rt.mux.HandleFunc("GET /api/v3/ui/forge-aliases", rt.handleUIForgeAliases)
	rt.mux.HandleFunc("POST /api/v3/ui/forge-aliases", rt.handleUICreateForgeAlias)
	rt.mux.HandleFunc("DELETE /api/v3/ui/forge-aliases/{alias_id}", rt.handleUIDeleteForgeAlias)
	rt.mux.HandleFunc("GET /api/v3/ui/people", rt.handleUIPeople)
	rt.mux.HandleFunc("GET /api/v3/ui/logins", rt.handleUILogins)
	rt.mux.HandleFunc("POST /api/v3/ui/logins/{login_id}/seen", rt.handleUILoginSeen)
	rt.mux.HandleFunc("GET /api/v3/ui/auth-factors", rt.handleUIAuthFactors)
	rt.mux.HandleFunc("GET /api/v3/ui/availabilities", rt.handleUIAvailabilities)
	rt.mux.HandleFunc("GET /api/v3/ui/machines/choices", rt.handleUIMachineChoices)
	rt.mux.HandleFunc("GET /api/v3/ui/telemetry", rt.handleUIGetTelemetry)
	rt.mux.HandleFunc("POST /api/v3/ui/telemetry", rt.handleUITelemetry)
	rt.mux.HandleFunc("POST /api/v3/ui/telemetry/reset", rt.handleUIResetTelemetry)
	rt.mux.HandleFunc("POST /api/v3/ui/logout", rt.handleUILogout)
	rt.mux.HandleFunc("GET /api/v3/pulse", rt.handlePulseParity)
	rt.mux.HandleFunc("GET /api/v3/activity", rt.handleActivityParity)
	rt.mux.HandleFunc("GET /api/v3/activity/history", rt.handleActivityHistoryParity)

	// Unified UI SSE stream.
	rt.mux.HandleFunc("GET /api/v3/ui/events", rt.handleUIEvents)

	if rt.deps.UI == nil {
		return
	}
	rt.mux.HandleFunc("GET /api/v3/ui/me", rt.handleUIMe)
	rt.mux.HandleFunc("GET /api/v3/ui/for-you", rt.handleUIForYou)
	rt.mux.HandleFunc("GET /api/v3/ui/overview", rt.handleUIOverview)
	rt.mux.HandleFunc("GET /api/v3/ui/network", rt.handleUINetwork)
	rt.mux.HandleFunc("GET /api/v3/ui/activity", rt.handleUIActivity)
}

func (rt *Router) requireUIOperator(r *http.Request) (domain.Actor, error) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		return domain.Actor{}, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required for UI endpoints.",
			"Sign in via POST /api/v3/ui/login.",
		)
	}
	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		return actor, nil
	}
	return domain.Actor{}, domain.Forbidden(
		apiv3.CodeNotOperator,
		"Human interface authentication is required for this endpoint.",
		"Authenticate with an interface session cookie.",
	)
}

func (rt *Router) handleSelfDoc(w http.ResponseWriter, _ *http.Request) {
	if rt.deps.UI != nil {
		httpx.WriteJSON(w, http.StatusOK, rt.deps.UI.SelfDoc())
		return
	}
	svc := app.NewUIService(nil, rt.deps.Clock, rt.deps.Version)
	httpx.WriteJSON(w, http.StatusOK, svc.SelfDoc())
}

func extractInterfaceCookie(r *http.Request) string {
	return readInterfaceCookie(r)
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiDocumentAuthor struct {
	AgentType string  `json:"agent_type"`
	External  bool    `json:"external,omitempty"`
	Handle    *string `json:"handle"`
	Machine   *string `json:"machine"`
	Name      string  `json:"name"`
}

// Fields follow the sorted JSON names, the order the former map encoder used.
type uiDocumentDetailResponse struct {
	ArchivedAt    *string                 `json:"archived_at"`
	ArchivedBy    string                  `json:"archived_by"`
	Audience      string                  `json:"audience"`
	Author        uiDocumentAuthor        `json:"author"`
	Blocks        *[]blockResponse        `json:"blocks,omitempty"`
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

func (rt *Router) handleUIGetDocument(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	docID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}

	row, err := rt.deps.UI.GetUIDocument(r.Context(), actor, docID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
	author := uiDocumentAuthor{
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
	out := uiDocumentDetailResponse{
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
	if row.DeckID != nil && rt.deps.Content != nil {
		if deck, dErr := rt.deps.Content.GetDeck(r.Context(), actor, row.ThreadID, *row.DeckID, httpx.QueryBool(r, "archived")); dErr == nil {
			blocks := make([]blockResponse, 0, len(deck.Blocks))
			for _, b := range deck.Blocks {
				blocks = append(blocks, blockToJSON(b))
			}
			rt.enrichBlocksWithPreviousVerdicts(r.Context(), blocks)
			out.Blocks = &blocks
		}
	}
	if refs := rt.reads().ResolveTextRefs(r.Context(), actor, row.Content); refs != nil {
		out.Refs = refs
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
