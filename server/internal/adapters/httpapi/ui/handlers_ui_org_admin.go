package ui

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
)

type orgCreatedJSON struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	DefaultTeamID int64  `json:"default_team_id"`
}

type orgRenamedJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// InvitationCreatedJSON is the POST /api/v3/ui/organizations/{org_id}/invitations response.
type InvitationCreatedJSON struct {
	ID        int64   `json:"id"`
	Code      string  `json:"code"`
	Role      string  `json:"role"`
	TeamID    *int64  `json:"team_id"`
	Label     *string `json:"label"`
	Email     *string `json:"email"`
	ExpiresAt string  `json:"expires_at"`
}

type invitationRevokedJSON struct {
	ID        int64  `json:"id"`
	RevokedAt string `json:"revoked_at"`
}

type teamCreatedJSON struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	OrganizationID int64    `json:"organization_id"`
	ContextTags    []string `json:"context_tags"`
}

type teamDeletedJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Deleted bool   `json:"deleted"`
}

func (h *Handler) handleUICreateOrganization(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.CreateOrganization(r.Context(), actor.UserID, body.Name)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, orgCreatedJSON{
		ID:            res.ID,
		Name:          res.Name,
		DefaultTeamID: res.DefaultTeamID,
	})
}

func (h *Handler) handleUIRenameOrganization(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	orgID, err := httpx.ParsePositiveID(r.PathValue("org_id"), "org_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	name, err := h.deps.UI.RenameOrganization(r.Context(), actor.UserID, orgID, body.Name)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, orgRenamedJSON{
		ID:   orgID,
		Name: name,
	})
}

func (h *Handler) handleUICreateInvitation(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	orgID, err := httpx.ParsePositiveID(r.PathValue("org_id"), "org_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Role   string  `json:"role"`
		TeamID *int64  `json:"team_id"`
		Label  *string `json:"label"`
		Email  *string `json:"email"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.CreateInvitation(r.Context(), uiapp.UICreateInvitationInput{
		ActorUserID: actor.UserID,
		OrgID:       orgID,
		Role:        body.Role,
		TeamID:      body.TeamID,
		Label:       body.Label,
		Email:       body.Email,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, InvitationCreatedJSON{
		ID:        res.ID,
		Code:      res.Code,
		Role:      res.Role,
		TeamID:    res.TeamID,
		Label:     res.Label,
		Email:     res.Email,
		ExpiresAt: res.ExpiresAt.Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleUIRevokeInvitation(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	orgID, err := httpx.ParsePositiveID(r.PathValue("org_id"), "org_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	invID, err := httpx.ParsePositiveID(r.PathValue("invitation_id"), "invitation_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	revokedAt, err := h.deps.UI.RevokeInvitation(r.Context(), actor.UserID, orgID, invID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, invitationRevokedJSON{
		ID:        invID,
		RevokedAt: revokedAt.Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleUICreateTeam(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	orgID, err := httpx.ParsePositiveID(r.PathValue("org_id"), "org_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.CreateTeam(r.Context(), actor.UserID, orgID, body.Name)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, teamCreatedJSON{
		ID:             res.ID,
		Name:           res.Name,
		OrganizationID: res.OrganizationID,
		ContextTags:    []string{},
	})
}

func (h *Handler) handleUIDeleteTeam(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	teamID, err := httpx.ParsePositiveID(r.PathValue("team_id"), "team_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.DeleteTeam(r.Context(), actor.UserID, teamID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, teamDeletedJSON{
		ID:      res.ID,
		Name:    res.Name,
		Deleted: true,
	})
}
