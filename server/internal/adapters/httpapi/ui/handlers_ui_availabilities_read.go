package ui

import (
	"context"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type AvailabilityItemJSON struct {
	ID        int64                        `json:"id"`
	Agent     AvailabilityAgentJSON        `json:"agent"`
	Team      AvailabilityTeamJSON         `json:"team"`
	Direction domain.AvailabilityDirection `json:"direction"`
	ExpiresAt *string                      `json:"expires_at"`
	Active    bool                         `json:"active"`
	GrantedAt string                       `json:"granted_at"`
	UpdatedAt *string                      `json:"updated_at"`
	Liaison   *AvailabilityLiaisonJSON     `json:"liaison"`
}

type AvailabilityLiaisonJSON struct {
	SessionID int64   `json:"session_id"`
	Code      *string `json:"code"`
	Role      *string `json:"role"`
	Open      bool    `json:"open"`
}

type AvailabilityAgentJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Machine string `json:"machine"`
}

type AvailabilityTeamJSON struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Organization string `json:"organization"`
}

type availabilitiesListJSON struct {
	Items []AvailabilityItemJSON `json:"items"`
}

func formatAvailabilityItem(item uiapp.UIAvailabilityItem) AvailabilityItemJSON {
	var liaison *AvailabilityLiaisonJSON
	if item.Liaison != nil {
		liaison = &AvailabilityLiaisonJSON{
			SessionID: item.Liaison.SessionID,
			Code:      item.Liaison.Code,
			Role:      item.Liaison.Role,
			Open:      item.Liaison.Open,
		}
	}
	return AvailabilityItemJSON{
		ID: item.ID,
		Agent: AvailabilityAgentJSON{
			ID:      item.AgentID,
			Name:    item.AgentName,
			Machine: item.MachineName,
		},
		Team: AvailabilityTeamJSON{
			ID:           item.TeamID,
			Name:         item.TeamName,
			Organization: item.OrgName,
		},
		Direction: domain.AvailabilityDirection(item.Direction),
		ExpiresAt: httpx.NullableTimeStr(item.ExpiresAt),
		Active:    item.Active,
		GrantedAt: item.GrantedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt: httpx.NullableTimeStr(item.UpdatedAt),
		Liaison:   liaison,
	}
}

// LoadAvailabilityViewByID reads one availability view for userID.
func (h *Handler) LoadAvailabilityViewByID(ctx context.Context, userID, availabilityID int64, now time.Time) (AvailabilityItemJSON, error) {
	if h.deps.UI == nil {
		return AvailabilityItemJSON{}, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"UI service is unavailable.",
			"Retry when the database is available.",
		)
	}
	item, err := h.deps.UI.GetAvailabilityView(ctx, userID, availabilityID, now)
	if err != nil {
		return AvailabilityItemJSON{}, err
	}
	return formatAvailabilityItem(item), nil
}

func (h *Handler) handleUIAvailabilities(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]AvailabilityItemJSON, 0)
	if h.deps.UI != nil {
		rows, err := h.deps.UI.ListAvailabilities(r.Context(), actor.UserID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		items = make([]AvailabilityItemJSON, 0, len(rows))
		for _, row := range rows {
			items = append(items, formatAvailabilityItem(row))
		}
	}
	httpx.WriteJSON(w, http.StatusOK, availabilitiesListJSON{Items: items})
}

type ActivityPartyJSON struct {
	Name             string  `json:"name"`
	Owner            *string `json:"owner"`
	PublicNameSource string  `json:"public_name_source,omitempty"`
}

func formatUIActivityParty(party uiapp.UIActivityParty) ActivityPartyJSON {
	return ActivityPartyJSON{
		Name:             party.Name,
		Owner:            party.Owner,
		PublicNameSource: party.PublicNameSource,
	}
}

type availabilityActivityJSON struct {
	AvailabilityID int64                          `json:"availability_id"`
	Team           AvailabilityTeamJSON           `json:"team"`
	Items          []AvailabilityActivityItemJSON `json:"items"`
}

type AvailabilityActivityItemJSON struct {
	MessageID int64                            `json:"message_id"`
	Role      domain.AvailabilityActivityRole  `json:"role"`
	State     domain.AvailabilityActivityState `json:"state"`
	At        string                           `json:"at"`
	Subject   string                           `json:"subject"`
	Excerpt   string                           `json:"excerpt"`
	Author    ActivityPartyJSON                `json:"author"`
	Taker     *ActivityPartyJSON               `json:"taker"`
	ThreadID  int64                            `json:"thread_id"`
}

// HandleUIAvailabilityActivity serves GET /api/v3/ui/availabilities/{availability_id}/activity.
func (h *Handler) HandleUIAvailabilityActivity(w http.ResponseWriter, r *http.Request) {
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

	res, err := h.deps.UI.GetAvailabilityActivity(r.Context(), actor.UserID, avID, func(ctx context.Context, ids []int64) map[int64]domain.PublicAgentName {
		return h.reads().ResolvePublicAgentNames(ctx, ids, nil)
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	items := make([]AvailabilityActivityItemJSON, 0, len(res.Items))
	for _, it := range res.Items {
		var taker *ActivityPartyJSON
		if it.Taker != nil {
			party := formatUIActivityParty(*it.Taker)
			taker = &party
		}
		items = append(items, AvailabilityActivityItemJSON{
			MessageID: it.MessageID,
			Role:      domain.AvailabilityActivityRole(it.Role),
			State:     domain.AvailabilityActivityState(it.State),
			At:        it.At.UTC().Format(time.RFC3339Nano),
			Subject:   it.Subject,
			Excerpt:   it.Excerpt,
			Author:    formatUIActivityParty(it.Author),
			Taker:     taker,
			ThreadID:  it.ThreadID,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, availabilityActivityJSON{
		AvailabilityID: res.AvailabilityID,
		Team: AvailabilityTeamJSON{
			ID:           res.Team.ID,
			Name:         res.Team.Name,
			Organization: res.Team.Organization,
		},
		Items: items,
	})
}

type teamAgentsJSON struct {
	Team  AvailabilityTeamJSON `json:"team"`
	Items []teamAgentItemJSON  `json:"items"`
}

type teamAgentOwnerJSON struct {
	Login       string `json:"login"`
	DisplayName string `json:"display_name"`
}

type teamAgentItemJSON struct {
	Ref              string             `json:"ref"`
	Name             string             `json:"name"`
	AgentType        string             `json:"agent_type"`
	IsMine           bool               `json:"is_mine"`
	Owner            teamAgentOwnerJSON `json:"owner"`
	Direction        string             `json:"direction"`
	ExpiresAt        *string            `json:"expires_at"`
	Listening        bool               `json:"listening"`
	Opening          bool               `json:"opening"`
	PublicNameSource string             `json:"public_name_source,omitempty"`
}

// HandleUITeamAgents serves GET /api/v3/ui/teams/{team_id}/agents.
func (h *Handler) HandleUITeamAgents(w http.ResponseWriter, r *http.Request) {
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

	res, err := h.deps.UI.ListTeamAgents(r.Context(), actor.UserID, teamID, func(ctx context.Context, ids []int64) map[int64]domain.PublicAgentName {
		return h.reads().ResolvePublicAgentNames(ctx, ids, nil)
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	items := make([]teamAgentItemJSON, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, teamAgentItemJSON{
			Ref:       it.Ref,
			Name:      it.Name,
			AgentType: httpx.FormatAgentTypeV3(it.AgentType),
			IsMine:    it.IsMine,
			Owner: teamAgentOwnerJSON{
				Login:       it.OwnerLogin,
				DisplayName: it.OwnerName,
			},
			Direction:        it.Direction,
			ExpiresAt:        httpx.NullableTimeStr(it.ExpiresAt),
			Listening:        it.Listening,
			Opening:          it.Opening,
			PublicNameSource: it.PublicNameSource,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, teamAgentsJSON{
		Team: AvailabilityTeamJSON{
			ID:           res.Team.ID,
			Name:         res.Team.Name,
			Organization: res.Team.Organization,
		},
		Items: items,
	})
}
