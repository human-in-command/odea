package ui

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type teamMemberAddedJSON struct {
	TeamID int64  `json:"team_id"`
	Login  string `json:"login"`
}

type teamMemberRemovedJSON struct {
	TeamID      int64   `json:"team_id"`
	Login       string  `json:"login"`
	ThreadsLeft []int64 `json:"threads_left"`
}

type orgMemberRemovedJSON struct {
	OrganizationID int64   `json:"organization_id"`
	Login          string  `json:"login"`
	ThreadsLeft    []int64 `json:"threads_left"`
}

type orgMemberRoleChangedJSON struct {
	OrganizationID int64          `json:"organization_id"`
	Login          string         `json:"login"`
	Role           domain.OrgRole `json:"role"`
}

// OrgAccountStateJSON is the response for organization account enable/disable actions.
type OrgAccountStateJSON struct {
	Login string                 `json:"login"`
	State domain.OrgAccountState `json:"state"`
}

func (h *Handler) handleUIAddTeamMember(w http.ResponseWriter, r *http.Request) {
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
	var body peopleLoginBody
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	login, err := h.deps.UI.AddTeamMember(r.Context(), actor.UserID, teamID, body.Login)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, teamMemberAddedJSON{
		TeamID: teamID,
		Login:  login,
	})
}

func (h *Handler) handleUIRemoveTeamMember(w http.ResponseWriter, r *http.Request) {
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
	loginParam := strings.TrimSpace(r.PathValue("login"))
	res, err := h.deps.UI.RemoveTeamMember(r.Context(), actor.UserID, teamID, loginParam)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, teamMemberRemovedJSON{
		TeamID:      teamID,
		Login:       res.Login,
		ThreadsLeft: res.ThreadsLeft,
	})
}

func (h *Handler) handleUILeaveOrganization(w http.ResponseWriter, r *http.Request) {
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
	res, err := h.deps.UI.LeaveOrganization(r.Context(), actor.UserID, orgID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, orgMemberRemovedJSON{
		OrganizationID: orgID,
		Login:          res.Login,
		ThreadsLeft:    res.ThreadsLeft,
	})
}

func (h *Handler) handleUIRemoveOrgMember(w http.ResponseWriter, r *http.Request) {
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
	res, err := h.deps.UI.RemoveOrgMember(r.Context(), actor.UserID, orgID, r.PathValue("login"))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, orgMemberRemovedJSON{
		OrganizationID: orgID,
		Login:          res.Login,
		ThreadsLeft:    res.ThreadsLeft,
	})
}

func (h *Handler) handleUIChangeOrgMemberRole(w http.ResponseWriter, r *http.Request) {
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
	var body orgMemberRoleBody
	if err := decodeJSONBody(r, &body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.UI.ChangeOrgMemberRole(r.Context(), actor.UserID, orgID, r.PathValue("login"), body.Role)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, orgMemberRoleChangedJSON{
		OrganizationID: orgID,
		Login:          res.Login,
		Role:           res.Role,
	})
}

func (h *Handler) handleUIDisableAccount(w http.ResponseWriter, r *http.Request) {
	h.handleUISetAccountState(w, r, "suspended")
}

func (h *Handler) handleUIEnableAccount(w http.ResponseWriter, r *http.Request) {
	h.handleUISetAccountState(w, r, "active")
}

func (h *Handler) handleUISetAccountState(w http.ResponseWriter, r *http.Request, targetState string) {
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
	login, err := h.deps.UI.SetOrgAccountState(r.Context(), actor.UserID, orgID, r.PathValue("login"), targetState)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, OrgAccountStateJSON{
		Login: login,
		State: domain.OrgAccountState(targetState),
	})
}
