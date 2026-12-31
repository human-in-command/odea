package ui

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleUIPeople(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	orgs := make([]peopleOrgEntry, 0)
	var mePayload *peopleMe
	var payloadUnread []apiv3.UnreadPart
	if h.deps.UI != nil {
		profile, err := h.deps.UI.GetMe(r.Context(), actor)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("load people profile: %w", err))
			return
		}
		if err == nil {
			mePayload = &peopleMe{
				Login:       profile.User.Login,
				DisplayName: profile.User.DisplayName,
				Email:       profile.User.Email,
			}
		}
		appOrgs, peopleErr := h.deps.UI.ListPeopleOrganizations(r.Context(), actor)
		if peopleErr != nil {
			httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("load people organizations: %w", peopleErr))
			return
		}
		orgs = make([]peopleOrgEntry, 0, len(appOrgs))
		for _, o := range appOrgs {
			orgs = append(orgs, peopleOrgEntryToJSON(o))
		}
		// The Work / Personal filter: teams follow their threads and availabilities.
		if contextMode != domain.SpaceKeyAll {
			teamVisible, teamsUnread := h.teamsVisibleUnder(r.Context(), actor.UserID, peopleTeamIDs(orgs), contextMode)
			filterPeopleByContext(orgs, teamVisible)
			payloadUnread = teamsUnread
		}
	}
	httpx.WriteJSON(w, http.StatusOK, peopleResponse{
		Me:            mePayload,
		PlatformAdmin: actor.CanAdmin(),
		Roles:         []string{"owner", "admin", "member", "guest"},
		Organizations: orgs,
		Unread:        payloadUnread,
	})
}

func (h *Handler) handleUIAdministeredOrganization(response http.ResponseWriter, request *http.Request) {
	actor, err := h.requireUIOperator(request)
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(response, request) {
		return
	}
	orgID, err := httpx.ParsePositiveID(request.PathValue("org_id"), "org_id")
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	org, err := h.deps.UI.GetAdministeredOrganization(request.Context(), actor, orgID)
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(response, http.StatusOK, peopleOrgToJSON(org))
}

func peopleOrgEntryToJSON(o uiapp.UIPeopleOrgEntry) peopleOrgEntry {
	if o.IsOwnSummary {
		return peopleOrgAdmin{
			ID:          o.ID,
			Name:        o.Name,
			State:       o.State,
			MyRole:      nil,
			CanManage:   false,
			MemberCount: o.MemberCount,
			TeamCount:   o.TeamCount,
		}
	}
	return peopleOrgToJSON(o)
}

func peopleOrgToJSON(o uiapp.UIPeopleOrgEntry) peopleOrg {
	members := make([]peopleMember, 0, len(o.Members))
	for _, m := range o.Members {
		members = append(members, peopleMember{
			Login:       m.Login,
			DisplayName: m.DisplayName,
			Email:       m.Email,
			State:       domain.OrgAccountState(m.State),
			Role:        m.Role,
			Since:       m.Since.UTC().Format(time.RFC3339Nano),
			IsMe:        m.IsMe,
		})
	}
	teams := make([]peopleTeam, 0, len(o.Teams))
	for _, tm := range o.Teams {
		item := newUIPeopleTeam(tm.ID, tm.Name, tm.IsDefault, tm.CreatedAt, tm.ThreadCount)
		item.ContextTags = httpx.NonNilContextTags(tm.ContextTags)
		item.Members = tm.Members
		teams = append(teams, item)
	}
	invitations := make([]peopleInvitation, 0, len(o.Invitations))
	for _, inv := range o.Invitations {
		invitations = append(invitations, peopleInvitation{
			ID:        inv.ID,
			TeamID:    inv.TeamID,
			Team:      httpx.DerefStrPtr(inv.Team),
			Role:      inv.Role,
			Label:     httpx.DerefStrPtr(inv.Label),
			Email:     httpx.DerefStrPtr(inv.Email),
			CreatedAt: inv.CreatedAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt: inv.ExpiresAt.UTC().Format(time.RFC3339Nano),
			UsedAt:    timePtrStr(inv.UsedAt),
			RevokedAt: timePtrStr(inv.RevokedAt),
			State:     domain.InvitationState(inv.State),
			CreatedBy: inv.CreatedBy,
			UsedBy:    inv.UsedBy,
		})
	}
	former := peopleFormerToJSON(o.Former)
	suspended := peopleFormerToJSON(o.Suspended)
	return peopleOrg{
		ID:          o.ID,
		Name:        o.Name,
		State:       domain.OrganizationState(o.State),
		MyRole:      o.MyRole,
		CanManage:   o.CanManage,
		Members:     members,
		Teams:       teams,
		Invitations: invitations,
		Former:      former,
		Suspended:   suspended,
	}
}

func peopleFormerToJSON(rows []uiapp.UIPeopleFormer) []peopleFormer {
	out := make([]peopleFormer, 0, len(rows))
	for _, f := range rows {
		out = append(out, peopleFormer{
			Login:       f.Login,
			DisplayName: f.DisplayName,
			Email:       f.Email,
			State:       domain.OrgAccountState(f.State),
			Elsewhere:   f.Elsewhere,
		})
	}
	return out
}

// newUIPeopleTeam builds one peopleTeam row from its team metadata.
func newUIPeopleTeam(tid int64, tname string, isDef bool, createdAt time.Time, threadCount int64) peopleTeam {
	return peopleTeam{
		ID:          tid,
		Name:        tname,
		IsDefault:   isDef,
		ThreadCount: threadCount,
		ContextTags: []string{},
		Members:     make([]string, 0),
		CreatedAt:   createdAt.UTC().Format(time.RFC3339Nano),
	}
}

// timePtrStr formats a nullable timestamp: nil stays nil (JSON null).
func timePtrStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}
