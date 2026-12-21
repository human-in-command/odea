package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) registerOrgAndAvailabilityRoutes(mux *http.ServeMux) {
	// UI permanent erase routes for documents, attachments, and messages (archives mount in httpapi).
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/documents/{document_id}/erase", h.handleUIEraseDocument)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/attachments/{attachment_id}/erase", h.handleUIEraseAttachment)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/messages/{message_id}/erase", h.handleUIEraseMessage)

	// UI availabilities and pending team invites.
	mux.HandleFunc("POST /api/v3/ui/availabilities", h.handleUICreateAvailability)
	mux.HandleFunc("PATCH /api/v3/ui/availabilities/{availability_id}", h.handleUIPatchAvailability)
	mux.HandleFunc("DELETE /api/v3/ui/availabilities/{availability_id}", h.handleUIDeleteAvailability)
	mux.HandleFunc("POST /api/v3/ui/pending-invites/{invite_id}/decide", h.handleUIDecidePendingInvite)

	// UI organizations, teams, memberships, accounts, and invitations.
	mux.HandleFunc("POST /api/v3/ui/organizations", h.handleUICreateOrganization)
	mux.HandleFunc("PATCH /api/v3/ui/organizations/{org_id}", h.handleUIRenameOrganization)
	mux.HandleFunc("POST /api/v3/ui/organizations/{org_id}/invitations", h.handleUICreateInvitation)
	mux.HandleFunc("POST /api/v3/ui/organizations/{org_id}/invitations/{invitation_id}/revoke", h.handleUIRevokeInvitation)
	mux.HandleFunc("POST /api/v3/ui/organizations/{org_id}/teams", h.handleUICreateTeam)
	mux.HandleFunc("DELETE /api/v3/ui/teams/{team_id}", h.handleUIDeleteTeam)
	mux.HandleFunc("POST /api/v3/ui/teams/{team_id}/members", h.handleUIAddTeamMember)
	mux.HandleFunc("DELETE /api/v3/ui/teams/{team_id}/members/{login}", h.handleUIRemoveTeamMember)
	mux.HandleFunc("POST /api/v3/ui/organizations/{org_id}/leave", h.handleUILeaveOrganization)
	mux.HandleFunc("DELETE /api/v3/ui/organizations/{org_id}/members/{login}", h.handleUIRemoveOrgMember)
	mux.HandleFunc("POST /api/v3/ui/organizations/{org_id}/accounts/{login}/disable", h.handleUIDisableAccount)
	mux.HandleFunc("POST /api/v3/ui/organizations/{org_id}/accounts/{login}/enable", h.handleUIEnableAccount)
	mux.HandleFunc("POST /api/v3/ui/invitations/preview", h.handleUIPreviewInvitation)
	mux.HandleFunc("POST /api/v3/ui/invitations/accept", h.handleUIAcceptInvitation)
}

func decodeJSONBody(r *http.Request, dst any) error {
	return httpx.DecodeJSON(nil, r, dst, 0)
}

func parseFlexibleSessionRef(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return strconv.FormatInt(n, 10)
	}
	return ""
}

func (h *Handler) spawnAvailabilityLiaison(
	ctx context.Context,
	actor domain.Actor,
	availabilityID int64,
	prep *uiapp.UILiaisonLaunchPrep,
) (httpx.LaunchResultJSON, error) {
	if h.deps.LaunchSession == nil {
		return httpx.LaunchResultJSON{}, errors.New("orchestration service not configured")
	}
	avID := availabilityID
	res, err := h.deps.LaunchSession(ctx, actor, LaunchSessionInput{
		Machine: prep.MachineName, Tool: prep.Tool, Model: prep.Model,
		Role: prep.Role, Brief: prep.Brief, Repo: prep.Repo, AvailabilityID: &avID,
	})
	if err != nil {
		return httpx.LaunchResultJSON{}, err
	}
	return res.LaunchResult, nil
}

// AvailabilityWithLaunchJSON is the POST/PATCH availability response when a liaison launch may run.
type AvailabilityWithLaunchJSON struct {
	Availability AvailabilityItemJSON    `json:"availability"`
	Launch       *httpx.LaunchResultJSON `json:"launch"`
}

type stopLiaisonJSON struct {
	SessionID int64  `json:"session_id"`
	Code      string `json:"code"`
	How       string `json:"how"`
}

type availabilityDeletedJSON struct {
	AvailabilityID int64            `json:"availability_id"`
	RevokedAt      string           `json:"revoked_at"`
	ThreadsLeft    []int64          `json:"threads_left"`
	StopLiaison    *stopLiaisonJSON `json:"stop_liaison"`
}

func (h *Handler) handleUICreateAvailability(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	var body struct {
		Agent     string          `json:"agent"`
		TeamID    int64           `json:"team_id"`
		Direction string          `json:"direction"`
		ExpiresAt *string         `json:"expires_at"`
		Liaison   string          `json:"liaison"`
		Session   json.RawMessage `json:"session"`
		Model     *string         `json:"model"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var modelStr string
	if body.Model != nil {
		modelStr = strings.TrimSpace(*body.Model)
	}
	res, err := h.deps.UI.CreateAvailability(r.Context(), uiapp.CreateAvailabilityInput{
		ActorUserID: actor.UserID, AgentRef: body.Agent, TeamID: body.TeamID,
		Direction: body.Direction, ExpiresAt: body.ExpiresAt, LiaisonMode: body.Liaison,
		SessionRef: parseFlexibleSessionRef(body.Session), Model: modelStr,
		OrchestrationEnabled: h.deps.HasOrchestration,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var launchPayload *httpx.LaunchResultJSON
	if res.LaunchPrep != nil {
		l, err := h.spawnAvailabilityLiaison(r.Context(), actor, res.AvailabilityID, res.LaunchPrep)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		launchPayload = &l
	}
	view, err := h.LoadAvailabilityViewByID(r.Context(), actor.UserID, res.AvailabilityID, res.Now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, AvailabilityWithLaunchJSON{
		Availability: view,
		Launch:       launchPayload,
	})
}

func parsePatchAvailabilityInput(actorUserID, avID int64, rawBody map[string]json.RawMessage, orchEnabled bool) (uiapp.PatchAvailabilityInput, error) {
	in := uiapp.PatchAvailabilityInput{
		ActorUserID:          actorUserID,
		AvailabilityID:       avID,
		OrchestrationEnabled: orchEnabled,
	}
	if rawDir, ok := rawBody["direction"]; ok && string(rawDir) != "null" {
		var dirStr string
		if err := json.Unmarshal(rawDir, &dirStr); err != nil {
			return uiapp.PatchAvailabilityInput{}, domain.InvalidInput(apiv3.CodeInvalidField, "Direction must be a string.", "Provide listen, open, or both.")
		}
		in.HasDirection = true
		in.Direction = dirStr
	}
	if rawExp, ok := rawBody["expires_at"]; ok {
		in.HasExpiresAt = true
		if string(rawExp) != "null" {
			var expStr string
			if err := json.Unmarshal(rawExp, &expStr); err != nil {
				return uiapp.PatchAvailabilityInput{}, domain.InvalidInput(apiv3.CodeInvalidField, "expires_at must be a timestamp or null.", "Provide an RFC3339 timestamp or null.")
			}
			in.ExpiresAt = &expStr
		}
	}
	if rawLiaison, ok := rawBody["liaison"]; ok && string(rawLiaison) != "null" {
		var liaisonMode string
		if err := json.Unmarshal(rawLiaison, &liaisonMode); err != nil {
			return uiapp.PatchAvailabilityInput{}, domain.InvalidInput(apiv3.CodeInvalidField, "liaison must be a string.", "Choose launch or designate.")
		}
		in.HasLiaison = true
		in.LiaisonMode = liaisonMode
		in.SessionRef = parseFlexibleSessionRef(rawBody["session"])
		if rawModel, ok := rawBody["model"]; ok && string(rawModel) != "null" {
			var modelStr string
			_ = json.Unmarshal(rawModel, &modelStr)
			in.Model = strings.TrimSpace(modelStr)
		}
	}
	return in, nil
}

func (h *Handler) handleUIPatchAvailability(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	avID, err := httpx.ParsePositiveID(r.PathValue("availability_id"), "availability_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var rawBody map[string]json.RawMessage
	if err := decodeJSONBody(r, &rawBody); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	in, err := parsePatchAvailabilityInput(actor.UserID, avID, rawBody, h.deps.HasOrchestration)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.PatchAvailability(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var launchPayload *httpx.LaunchResultJSON
	if res.LaunchPrep != nil {
		l, err := h.spawnAvailabilityLiaison(r.Context(), actor, res.AvailabilityID, res.LaunchPrep)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		launchPayload = &l
	}
	view, err := h.LoadAvailabilityViewByID(r.Context(), actor.UserID, res.AvailabilityID, res.Now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, AvailabilityWithLaunchJSON{
		Availability: view,
		Launch:       launchPayload,
	})
}

func (h *Handler) handleUIDeleteAvailability(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	avID, err := httpx.ParsePositiveID(r.PathValue("availability_id"), "availability_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.RevokeAvailability(r.Context(), actor.UserID, avID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var stopLiaison *stopLiaisonJSON
	if res.StopLiaison != nil {
		stopLiaison = &stopLiaisonJSON{
			SessionID: res.StopLiaison.SessionID,
			Code:      res.StopLiaison.Code,
			How:       res.StopLiaison.How,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, availabilityDeletedJSON{
		AvailabilityID: res.AvailabilityID,
		RevokedAt:      res.RevokedAt.Format(time.RFC3339Nano),
		ThreadsLeft:    res.ThreadsLeft,
		StopLiaison:    stopLiaison,
	})
}
