package projects

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	projectsapp "odea/server/internal/app/projects"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type handler struct {
	svc    *projectsapp.Service
	reads  *httpx.ReadModel
	logger *slog.Logger
}

// Register mounts the project directory, spaces, thread sheets, and published services routes on mux.
func Register(mux *http.ServeMux, svc *projectsapp.Service, reads *httpx.ReadModel, logger *slog.Logger) {
	h := &handler{
		svc:    svc,
		reads:  reads,
		logger: logger,
	}
	h.registerProjectRoutes(mux)
}

func (h *handler) registerProjectRoutes(mux *http.ServeMux) {
	// Project directory (agent & UI mirrors).
	mux.HandleFunc("GET /api/v3/projects", h.handleListProjects)
	mux.HandleFunc("POST /api/v3/projects", h.handleCreateProject)
	mux.HandleFunc("GET /api/v3/projects/who-handles", h.handleWhoHandles)
	mux.HandleFunc("GET /api/v3/projects/summary", h.handleProjectsSummary)
	mux.HandleFunc("GET /api/v3/projects/by-name", h.handleGetProjectByNameQuery)
	mux.HandleFunc("POST /api/v3/projects/same", h.handleDeclareSame)
	mux.HandleFunc("POST /api/v3/projects/drifts", h.handlePushDrifts)
	mux.HandleFunc("GET /api/v3/projects/{repo_id}", h.handleGetProject)
	mux.HandleFunc("GET /api/v3/projects/{repo_id}/{sub}", h.handleGetProjectSub)
	mux.HandleFunc("PUT /api/v3/projects/{repo_id}/sheet", h.handleWriteSheet)
	mux.HandleFunc("POST /api/v3/projects/{repo_id}/sheet/check", h.handleCheckSheet)
	mux.HandleFunc("POST /api/v3/projects/{repo_id}/verify", h.handleVerifySheet)
	mux.HandleFunc("POST /api/v3/projects/{repo_id}/dispute", h.handleDisputeSheet)
	mux.HandleFunc("POST /api/v3/projects/{repo_id}/unmerge", h.handleUnmergeProject)
	mux.HandleFunc("PUT /api/v3/projects/{repo_id}/presences/{machine}", h.handleWritePresence)
	mux.HandleFunc("PUT /api/v3/projects/{repo_id}/presences/{machine}/measured", h.handleWriteMeasuredPresence)
	mux.HandleFunc("GET /api/v3/projects/{repo_id}/versions/{version}", h.handleGetVersion)
	mux.HandleFunc("GET /api/v3/forge-aliases", h.handleListForgeAliases)

	// UI mirrors and operator-only project directory actions.
	mux.HandleFunc("GET /api/v3/ui/projects", h.handleListProjects)
	mux.HandleFunc("GET /api/v3/ui/projects/colors", h.handleProjectColors)
	mux.HandleFunc("POST /api/v3/ui/projects", h.handleCreateProject)
	mux.HandleFunc("POST /api/v3/ui/projects/same", h.handleDeclareSame)
	mux.HandleFunc("POST /api/v3/ui/projects/alerts/{alert_id}/resolve", h.handleResolveAlert)
	mux.HandleFunc("GET /api/v3/ui/projects/{repo_id}", h.handleGetProject)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/sheet", h.handleWriteSheet)
	mux.HandleFunc("POST /api/v3/ui/projects/{repo_id}/sheet/check", h.handleCheckSheet)
	mux.HandleFunc("POST /api/v3/ui/projects/{repo_id}/sheet/{version}/restore", h.handleRestoreVersion)
	mux.HandleFunc("POST /api/v3/ui/projects/{repo_id}/verify", h.handleVerifySheet)
	mux.HandleFunc("POST /api/v3/ui/projects/{repo_id}/dispute", h.handleDisputeSheet)
	mux.HandleFunc("POST /api/v3/ui/projects/{repo_id}/unmerge", h.handleUnmergeProject)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/presences/{machine}", h.handleWritePresence)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/keys", h.handleUpdateKeys)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/spaces", h.handleSetProjectSpaces)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/status", h.handleSetProjectStatus)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/client-zdr", h.handleSetClientZDR)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/no-supervised", h.handleSetNoSupervised)
	mux.HandleFunc("GET /api/v3/ui/projects/{repo_id}/auto-answers", h.handleGetProjectAutoAnswers)
	mux.HandleFunc("PUT /api/v3/ui/projects/{repo_id}/auto-answers", h.handleSetProjectAutoAnswers)
	mux.HandleFunc("POST /api/v3/ui/projects/{repo_id}/mandate", h.handleSetMandate)
	mux.HandleFunc("DELETE /api/v3/ui/projects/{repo_id}/mandate", h.handleRevokeMandate)
	h.registerSpaceRoutes(mux)

	// Thread sheet isolation & visibility.
	mux.HandleFunc("GET /api/v3/threads/{thread_id}/sheets", h.handleListThreadSheets)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/sheets", h.handleUIListThreadSheets)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/sheets/{repo_id}", h.handleUISetThreadSheetVisibility)

	// Published services & collector exposure audit.
	mux.HandleFunc("GET /api/v3/services", h.handleListServices)
	mux.HandleFunc("POST /api/v3/services", h.handleCreateService)
	mux.HandleFunc("GET /api/v3/services/published", h.handleListPublishedServicesCollector)
	mux.HandleFunc("PUT /api/v3/services/{service_id}/exposure", h.handleWriteServiceExposure)
	mux.HandleFunc("GET /api/v3/ui/services", h.handleListServices)
	mux.HandleFunc("POST /api/v3/ui/services/{service_id}/publish", h.handleWithdrawService)
}

func (h *handler) handleListForgeAliases(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if actor.UserID <= 0 || actor.Kind == domain.ActorGateway {
		httpx.WriteJSON(w, http.StatusOK, httpx.ForgeAliasesPayload{Items: make([]httpx.ForgeAliasJSON, 0)})
		return
	}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 && h.svc != nil {
		isLiaison, err := h.svc.IsSessionLiaison(r.Context(), actor.SessionID)
		if err != nil {
			httpx.WriteError(w, r, h.logger, fmt.Errorf("check liaison session: %w", err))
			return
		}
		if isLiaison {
			httpx.WriteJSON(w, http.StatusOK, httpx.ForgeAliasesPayload{Items: make([]httpx.ForgeAliasJSON, 0)})
			return
		}
	}
	items, err := h.listForgeAliasesForOwner(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, fmt.Errorf("list forge aliases: %w", err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ForgeAliasesPayload{Items: items})
}

func (h *handler) requireProjectsService(w http.ResponseWriter, r *http.Request) bool {
	if h.svc == nil {
		httpx.WriteError(w, r, h.logger, fmt.Errorf("projects service not configured"))
		return false
	}
	return true
}

func (h *handler) handleListProjects(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	contextMode, err := h.reads.ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	q := r.URL.Query().Get("q")
	status := r.URL.Query().Get("status")
	res, err := h.svc.ListProjects(r.Context(), actor, q, status)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.ProjectViewJSON, 0, len(res.Items))
	colors := h.loadProjectColors(r.Context())
	activeCount := 0
	archivedCount := 0
	withoutSheet := 0
	toReview := 0
	disputed := 0
	staleCount := 0
	for _, pv := range res.Items {
		// Space filter: projects outside the selected space are absent and count nowhere.
		if !domain.SpaceVisible(pv.Repository.Spaces, pv.Repository.AllSpaces, contextMode) {
			continue
		}
		item := h.enrichProjectItemJSONWith(r.Context(), pv, false, colors)
		items = append(items, item)
		if pv.Repository.Status == "archived" {
			archivedCount++
		} else {
			activeCount++
		}
		if pv.Sheet == nil {
			withoutSheet++
		} else if pv.Stale {
			staleCount++
		}
		if pv.Repository.Mark == "to_review" {
			toReview++
		}
		if pv.Repository.Mark == "disputed" {
			disputed++
		}
	}
	payload := httpx.ProjectListPayload{
		Items: items,
		Count: res.Count,
	}
	if strings.HasPrefix(r.URL.Path, "/api/v3/ui/") {
		payload.Summary = &httpx.ProjectListSummaryJSON{
			Total:        len(items),
			Active:       activeCount,
			Archived:     archivedCount,
			WithoutSheet: withoutSheet,
			ToReview:     toReview,
			Disputed:     disputed,
			Stale:        staleCount,
		}
		forgeAliases := h.listProjectForgeAliasesJSON(r.Context(), actor)
		payload.ForgeAliases = &forgeAliases
		machines := h.listProjectMachinesJSON(r.Context(), actor)
		payload.Machines = &machines
	}
	if res.ConfidentialityNotice != "" {
		payload.ConfidentialityNotice = res.ConfidentialityNotice
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func (h *handler) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body repositoryCreateBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.CreateProject(r.Context(), actor, projectsapp.CreateProjectInput{
		DisplayName: body.DisplayName,
		Remote:      body.Remote,
		Path:        body.Path,
		Role:        body.Role,
		Machine:     body.Machine,
		Status:      body.Status,
		Spaces:      body.Spaces,
		AllSpaces:   body.AllSpaces,
	})
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, h.projectViewJSON(r.Context(), view))
}

func (h *handler) handleGetProject(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.GetProject(r.Context(), actor, repoID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleGetProjectByNameQuery(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		httpx.WriteError(w, r, h.logger, domain.InvalidInput(apiv3.CodeInvalidField, "name query parameter is required.", "Pass ?name=<display_name>."))
		return
	}
	view, err := h.svc.GetProjectByName(r.Context(), actor, name)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleGetProjectSub(w http.ResponseWriter, r *http.Request) {
	repoSeg := r.PathValue("repo_id")
	sub := r.PathValue("sub")
	if repoSeg == "by-name" {
		if !h.requireProjectsService(w, r) {
			return
		}
		actor, _ := httpx.ActorFromContext(r.Context())
		view, err := h.svc.GetProjectByName(r.Context(), actor, strings.TrimSpace(sub))
		if err != nil {
			httpx.WriteError(w, r, h.logger, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
		return
	}
	if sub == "versions" {
		h.handleListVersions(w, r)
		return
	}
	httpx.WriteAPINotFound(w, r, h.logger)
}

func (h *handler) handleWhoHandles(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	topic := r.URL.Query().Get("topic")
	res, err := h.svc.WhoHandles(r.Context(), actor, topic)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *handler) handleProjectColors(writer http.ResponseWriter, request *http.Request) {
	if !h.requireProjectsService(writer, request) {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	repos, err := h.svc.ProjectColorCatalog(request.Context(), actor)
	if err != nil {
		httpx.WriteError(writer, request, h.logger, err)
		return
	}
	colors := h.loadProjectColors(request.Context())
	items := make([]projectColorJSON, 0, len(repos))
	for _, repo := range repos {
		key := httpx.ProjectColorKey(repo.DisplayName, repo.CanonicalKey)
		color := httpx.ProjectColor(colors, key)
		items = append(items, projectColorJSON{
			ColorKey:    key,
			DisplayName: repo.DisplayName,
			ColorSlot:   color.Slot,
			ColorHex:    color.Color,
		})
	}
	httpx.WriteJSON(writer, http.StatusOK, projectColorsPayload{Items: items, Count: len(items)})
}

func (h *handler) handleProjectsSummary(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	status := r.URL.Query().Get("status")
	machine := r.URL.Query().Get("machine")
	items, err := h.svc.ProjectsSummary(r.Context(), actor, status, machine)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	out := make([]httpx.ProjectSummaryJSON, 0, len(items))
	for _, it := range items {
		pres := make([]httpx.PresenceJSON, 0, len(it.Presences))
		for _, p := range it.Presences {
			pres = append(pres, presenceToJSON(p))
		}
		out = append(out, httpx.ProjectSummaryJSON{
			ID:              it.ID,
			CanonicalKey:    it.CanonicalKey,
			KeyAliases:      httpx.NonNilStrings(it.KeyAliases),
			DisplayName:     it.DisplayName,
			Title:           it.Title,
			Mission:         it.Mission,
			Status:          domain.ProjectStatus(it.Status),
			ProjectKey:      it.ProjectKey,
			CurrentVersion:  it.CurrentVersion,
			ModifiedAt:      httpx.NullableTimeStr(it.ModifiedAt),
			VerifiedAt:      httpx.NullableTimeStr(it.VerifiedAt),
			Stale:           it.Stale,
			Mark:            httpx.NullableStrPtr(it.Mark),
			OpenDriftsCount: it.OpenDriftsCount,
			Spaces:          httpx.NonNilStrings(it.Spaces),
			AllSpaces:       it.AllSpaces,
			Presences:       pres,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ProjectsSummaryPayload{
		Items: out,
		Count: len(out),
	})
}

func (h *handler) handleUpdateKeys(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body repositoryKeysBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.UpdateKeys(r.Context(), actor, repoID, body.CanonicalKey, body.KeyAliases)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleSetProjectSpaces(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body projectSpacesBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.SetRepositorySpaces(r.Context(), actor, repoID, body.Spaces, body.AllSpaces)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleSetProjectStatus(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body projectStatusBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	view, err := h.svc.SetRepositoryStatus(r.Context(), actor, repoID, body.Status)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}
