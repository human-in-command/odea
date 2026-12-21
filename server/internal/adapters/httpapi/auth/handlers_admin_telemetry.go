package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

const (
	telemetryRecentHandoffs    = 20
	telemetryRecentArbitration = 30
	telemetryRecentFeedback    = 20
	telemetryMaxConductAgents  = 30
)

type agentFeedbackItem struct {
	ID          int64                      `json:"id"`
	OwnerUserID *int64                     `json:"owner_user_id,omitempty"`
	SessionID   *int64                     `json:"session_id,omitempty"`
	ActorHandle string                     `json:"actor_handle"`
	Category    string                     `json:"category"`
	Title       string                     `json:"title"`
	Detail      string                     `json:"detail"`
	Command     string                     `json:"command"`
	ThreadID    *int64                     `json:"thread_id,omitempty"`
	Status      domain.AgentFeedbackStatus `json:"status"`
	TriageNote  string                     `json:"triage_note"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`
}

func feedbackRowToJSON(row authports.AgentFeedbackRow) agentFeedbackItem {
	return agentFeedbackItem{
		ID:          row.ID,
		OwnerUserID: row.OwnerUserID,
		SessionID:   row.SessionID,
		ActorHandle: row.ActorHandle,
		Category:    row.Category,
		Title:       row.Title,
		Detail:      row.Detail,
		Command:     row.Command,
		ThreadID:    row.ThreadID,
		Status:      domain.AgentFeedbackStatus(row.Status),
		TriageNote:  row.TriageNote,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

type createFeedbackRequest struct {
	Category string `json:"category"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Command  string `json:"command"`
	ThreadID *int64 `json:"thread_id"`
}

type patchFeedbackRequest struct {
	Status     *string `json:"status"`
	TriageNote *string `json:"triage_note"`
}

func (h *handler) registerAdminTelemetryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v3/feedback", h.handleCreateFeedback)
	mux.HandleFunc("GET /api/v3/admin/feedback", h.handleAdminListFeedback)
	mux.HandleFunc("PATCH /api/v3/admin/feedback/{id}", h.handleAdminPatchFeedback)
	mux.HandleFunc("GET /api/v3/admin/telemetry/functional", h.handleAdminFunctionalTelemetry)
}

func (h *handler) requirePlatformAdmin(r *http.Request) (domain.Actor, error) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.IsAuthenticated() {
		return domain.Actor{}, domain.Unauthorized(apiv3.CodeMissingToken, "Authentication is required for this endpoint.", "Sign in as a platform administrator and retry.")
	}
	if !actor.PlatformAdmin {
		return domain.Actor{}, domain.Forbidden(apiv3.CodeNotPlatformAdmin, "This endpoint is restricted to platform administrators.", "Sign in as a platform administrator.")
	}
	return actor, nil
}

func actorFeedbackHandle(actor domain.Actor) string {
	if actor.AgentName != "" && actor.MachineName != "" {
		return actor.AgentName + "@" + actor.MachineName
	}
	if actor.AgentName != "" {
		return actor.AgentName
	}
	if actor.UserLogin != "" {
		return actor.UserLogin
	}
	if actor.MachineName != "" {
		return actor.MachineName
	}
	return string(actor.Kind)
}

func (h *handler) handleCreateFeedback(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.IsAuthenticated() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Unauthorized(apiv3.CodeMissingToken, "Authentication is required to submit feedback.", "Authenticate with a session, machine, or operator credential and retry."))
		return
	}
	if h.deps.Auth == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("auth service is not configured"))
		return
	}
	var req createFeedbackRequest
	if err := httpx.DecodeJSON(w, r, &req, 64<<10); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var ownerUserID, sessionID *int64
	if actor.UserID > 0 {
		uid := actor.UserID
		ownerUserID = &uid
	}
	if actor.SessionID > 0 {
		sid := actor.SessionID
		sessionID = &sid
	}
	row, err := h.deps.Auth.CreateAgentFeedback(r.Context(), authapp.CreateAgentFeedbackInput{
		OwnerUserID: ownerUserID, SessionID: sessionID, ActorHandle: actorFeedbackHandle(actor),
		Category: req.Category, Title: req.Title, Detail: req.Detail, Command: req.Command, ThreadID: req.ThreadID,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, feedbackRowToJSON(row))
}

func (h *handler) handleAdminListFeedback(w http.ResponseWriter, r *http.Request) {
	if _, err := h.requirePlatformAdmin(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Auth == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("auth service is not configured"))
		return
	}
	rows, err := h.deps.Auth.ListAgentFeedback(r.Context(), r.URL.Query().Get("status"), r.URL.Query().Get("limit"))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]agentFeedbackItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, feedbackRowToJSON(row))
	}
	httpx.WriteJSON(w, http.StatusOK, adminFeedbackListJSON{Items: items, Count: len(items)})
}

func (h *handler) handleAdminPatchFeedback(w http.ResponseWriter, r *http.Request) {
	if _, err := h.requirePlatformAdmin(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Auth == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("auth service is not configured"))
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Path parameter 'id' must be a positive integer.", "Pass a valid feedback ID."))
		return
	}
	var req patchFeedbackRequest
	if err := httpx.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	row, err := h.deps.Auth.UpdateAgentFeedback(r.Context(), authapp.UpdateAgentFeedbackInput{ID: id, Status: req.Status, TriageNote: req.TriageNote})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, feedbackRowToJSON(row))
}

func (h *handler) handleAdminFunctionalTelemetry(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requirePlatformAdmin(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	ctx := r.Context()
	now := h.deps.Clock.Now().UTC()

	endpoints := h.deps.FunctionalMetrics.Snapshot()
	handoffs := h.queryHandoffsTelemetry(ctx)
	arbitration := h.queryArbitrationTelemetry(ctx)
	feedback := h.queryFeedbackTelemetry(ctx)
	technical := h.queryTechnicalTelemetry(ctx, now)
	conduct := h.queryConductTelemetry(ctx, actor.UserID, now)
	var commands domain.CommandUsageReport
	if h.deps.QueryCommandUsage != nil {
		commands = h.deps.QueryCommandUsage(ctx, actor.UserID, now)
	}

	httpx.WriteJSON(w, http.StatusOK, adminTelemetryJSON{
		ServerTime:  now.Format(time.RFC3339Nano),
		Endpoints:   endpoints,
		Handoffs:    handoffs,
		Arbitration: arbitration,
		Feedback:    feedback,
		Technical:   technical,
		Conduct:     conduct,
		Commands:    commands,
	})
}

func (h *handler) queryConductTelemetry(ctx context.Context, viewerUserID int64, now time.Time) domain.ConductTelemetryReport {
	out := domain.ConductTelemetryReport{
		Window7d:  domain.EmptyConductWindowReport(7),
		Window30d: domain.EmptyConductWindowReport(30),
	}
	if h.deps.Conduct == nil {
		return out
	}
	logger := h.deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if w7, err := h.deps.Conduct.QueryConductWindow(ctx, 7, now.AddDate(0, 0, -7), telemetryMaxConductAgents); err == nil {
		out.Window7d = w7
	} else {
		logger.Warn("conduct telemetry query failed", slog.Int("days", 7), slog.Any("error", err))
	}
	if w30, err := h.deps.Conduct.QueryConductWindow(ctx, 30, now.AddDate(0, 0, -30), telemetryMaxConductAgents); err == nil {
		out.Window30d = w30
	} else {
		logger.Warn("conduct telemetry query failed", slog.Int("days", 30), slog.Any("error", err))
	}
	h.maskConductAgentHandles(ctx, viewerUserID, &out.Window7d, &out.Window30d)
	return out
}

// maskConductAgentHandles applies the #16 public agent name resolver to every
// foreign-owned agent in conduct telemetry so another user's raw folder name
// or machine hostname never appears in /admin.
func (h *handler) maskConductAgentHandles(ctx context.Context, viewerUserID int64, windows ...*domain.ConductWindowReport) {
	foreignIDs := collectForeignConductAgentIDs(viewerUserID, windows...)
	if len(foreignIDs) == 0 {
		return
	}
	pubNames := h.deps.Reads.ResolvePublicAgentNames(ctx, foreignIDs, nil)
	for _, w := range windows {
		if w == nil || len(w.ByAgent) == 0 {
			continue
		}
		for i := range w.ByAgent {
			a := &w.ByAgent[i]
			if !httpx.IsForeignOwner(viewerUserID, a.OwnerUserID) {
				continue
			}
			if pn, ok := pubNames[a.AgentID]; ok && strings.TrimSpace(pn.Name) != "" {
				a.AgentHandle = pn.Name
			} else {
				a.AgentHandle = fmt.Sprintf("agent #%d", a.AgentID)
			}
		}
		sortConductWindowByAgent(w)
	}
}

func collectForeignConductAgentIDs(viewerUserID int64, windows ...*domain.ConductWindowReport) []int64 {
	var foreignIDs []int64
	seen := make(map[int64]struct{})
	for _, w := range windows {
		if w == nil {
			continue
		}
		for _, a := range w.ByAgent {
			if a.AgentID <= 0 || !httpx.IsForeignOwner(viewerUserID, a.OwnerUserID) {
				continue
			}
			if _, ok := seen[a.AgentID]; !ok {
				seen[a.AgentID] = struct{}{}
				foreignIDs = append(foreignIDs, a.AgentID)
			}
		}
	}
	return foreignIDs
}

func sortConductWindowByAgent(w *domain.ConductWindowReport) {
	sort.Slice(w.ByAgent, func(i, j int) bool {
		ti := w.ByAgent[i].Reminded + w.ByAgent[i].Blocked
		tj := w.ByAgent[j].Reminded + w.ByAgent[j].Blocked
		if ti != tj {
			return ti > tj
		}
		if w.ByAgent[i].AgentHandle != w.ByAgent[j].AgentHandle {
			return w.ByAgent[i].AgentHandle < w.ByAgent[j].AgentHandle
		}
		return w.ByAgent[i].AgentID < w.ByAgent[j].AgentID
	})
}

func (h *handler) queryHandoffsTelemetry(ctx context.Context) handoffsTelemetryJSON {
	recent := make([]handoffRecentJSON, 0)
	out := handoffsTelemetryJSON{
		Total:          int64(0),
		Done:           int64(0),
		Abandoned:      int64(0),
		Pending:        int64(0),
		AvgCompletionS: 0.0,
		Recent:         recent,
	}
	if h.deps.Auth == nil {
		return out
	}
	data := h.deps.Auth.GetHandoffsTelemetry(ctx, telemetryRecentHandoffs)
	out.Total = data.Total
	out.Done = data.Done
	out.Abandoned = data.Abandoned
	out.Pending = data.Pending
	out.AvgCompletionS = data.AvgCompletionS
	for _, row := range data.Recent {
		recent = append(recent, handoffRecentJSON{
			ID:                 row.ID,
			SessionID:          row.SessionID,
			AgentID:            row.AgentID,
			State:              domain.HandoffState(row.State),
			RequesterKind:      row.RequesterKind,
			RequesterHandle:    row.RequesterHandle,
			EndMode:            row.EndMode,
			Reason:             row.Reason,
			RequestedAt:        row.RequestedAt,
			DepositedAt:        row.DepositedAt,
			DoneAt:             row.DoneAt,
			SuccessorSessionID: row.SuccessorSessionID,
		})
	}
	out.Recent = recent
	return out
}

func (h *handler) queryArbitrationTelemetry(ctx context.Context) arbitrationTelemetryJSON {
	byKind := make([]arbitrationKindCountJSON, 0)
	byTool := make([]arbitrationToolCountJSON, 0)
	recent := make([]arbitrationRecentJSON, 0)
	out := arbitrationTelemetryJSON{
		Summary: arbitrationSummaryJSON{
			Total:  int64(0),
			ByKind: byKind,
			ByTool: byTool,
		},
		Recent: recent,
	}
	if h.deps.Auth == nil {
		return out
	}

	data := h.deps.Auth.GetArbitrationTelemetry(ctx, telemetryRecentArbitration)
	for _, k := range data.ByKind {
		byKind = append(byKind, arbitrationKindCountJSON{Kind: domain.ArbitrationKind(k.Key), Count: k.Count})
	}
	for _, tl := range data.ByTool {
		byTool = append(byTool, arbitrationToolCountJSON{ChosenTool: tl.Key, Count: tl.Count})
	}
	for _, row := range data.Recent {
		quota := json.RawMessage("{}")
		if len(row.RawQuota) > 0 && json.Valid(row.RawQuota) {
			quota = json.RawMessage(row.RawQuota)
		}
		recent = append(recent, arbitrationRecentJSON{
			ID:              row.ID,
			OwnerUserID:     row.OwnerUserID,
			Kind:            domain.ArbitrationKind(row.Kind),
			RequestedLevel:  row.RequestedLevel,
			ChosenTool:      row.ChosenTool,
			ChosenModel:     row.ChosenModel,
			AccountProvider: row.AccountProvider,
			Reason:          row.Reason,
			QuotaSnapshot:   quota,
			CreatedAt:       row.CreatedAt,
		})
	}

	out.Summary = arbitrationSummaryJSON{
		Total:  data.Total,
		ByKind: byKind,
		ByTool: byTool,
	}
	out.Recent = recent
	return out
}

func (h *handler) queryFeedbackTelemetry(ctx context.Context) feedbackTelemetryJSON {
	recent := make([]agentFeedbackItem, 0)
	out := feedbackTelemetryJSON{
		OpenCount:  int64(0),
		TotalCount: int64(0),
		Recent:     recent,
	}
	if h.deps.Auth == nil {
		return out
	}

	data := h.deps.Auth.GetFeedbackTelemetry(ctx, telemetryRecentFeedback)
	for _, row := range data.Recent {
		recent = append(recent, feedbackRowToJSON(row))
	}
	out.OpenCount = data.OpenCount
	out.TotalCount = data.TotalCount
	out.Recent = recent
	return out
}

func (h *handler) queryTechnicalTelemetry(ctx context.Context, now time.Time) technicalTelemetryJSON {
	var activeSSE int64
	if h.deps.Metrics != nil {
		activeSSE = h.deps.Metrics.ActiveSSEStreams()
	}
	uiTelemetry24h := h.deps.Telemetry.CountFrontSince(now.Add(-24 * time.Hour))

	var dbOK bool
	var incidents24h int64
	if h.deps.Auth != nil {
		dbOK, incidents24h = h.deps.Auth.GetTechnicalDBTelemetry(ctx)
	}

	return technicalTelemetryJSON{
		ActiveSSEStreams:      activeSSE,
		UITelemetry24h:        uiTelemetry24h,
		ConnectorIncidents24h: incidents24h,
		DBOK:                  dbOK,
	}
}
