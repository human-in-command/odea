package ui

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// ForYouJoinRequestJSON is an unresolved entry request shown in For You.
// External, owner_display_name, and public_name_source are absent when unset;
// repository, session_code, and session_role serialize as null when unset.
type ForYouJoinRequestJSON struct {
	httpx.ForYouSpaces
	Agent            string  `json:"agent"`
	AgentType        string  `json:"agent_type"`
	External         bool    `json:"external,omitempty"`
	ID               int64   `json:"id"`
	OwnerDisplayName *string `json:"owner_display_name,omitempty"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
	Reason           string  `json:"reason"`
	Ref              string  `json:"ref"`
	Repository       *string `json:"repository"`
	RequestedOn      string  `json:"requested_on"`
	SessionCode      *string `json:"session_code"`
	SessionRole      *string `json:"session_role"`
	ThreadID         int64   `json:"thread_id"`
	ThreadSubject    string  `json:"thread_subject"`
	Who              string  `json:"who"`
}

func (j *ForYouJoinRequestJSON) SpacedThreadID() int64 { return j.ThreadID }

// LoadForYouJoinRequests reads unresolved join requests surfaced in For You.
func (h *Handler) LoadForYouJoinRequests(ctx context.Context, userID int64, now time.Time) []ForYouJoinRequestJSON {
	if h.deps.UI == nil {
		return make([]ForYouJoinRequestJSON, 0)
	}
	sections, err := h.deps.UI.ListForYouSections(ctx, userID, now.Add(-48*time.Hour), now)
	if err != nil {
		return make([]ForYouJoinRequestJSON, 0)
	}
	return h.buildForYouJoinRequests(ctx, userID, sections.JoinRequests)
}

func (h *Handler) buildForYouJoinRequests(ctx context.Context, userID int64, rawList []uiports.UIForYouJoinRequestRow) []ForYouJoinRequestJSON {
	joinRequestsOut := make([]ForYouJoinRequestJSON, 0, len(rawList))
	if len(rawList) == 0 {
		return joinRequestsOut
	}
	var foreignIDs []int64
	var teamIDs []int64
	for _, r := range rawList {
		own := r.OwnerUserID == nil || *r.OwnerUserID == userID
		if !own && !domain.IsHumanAgentType(r.AgentType) && !domain.IsGuestAgentType(r.AgentType) {
			foreignIDs = append(foreignIDs, r.AgentID)
			if r.TeamID != nil && *r.TeamID > 0 {
				teamIDs = append(teamIDs, *r.TeamID)
			}
		}
	}
	pubNames := h.reads().ResolvePublicAgentNames(ctx, foreignIDs, nil)
	availByTeam := h.reads().LookupAgentAvailabilityRefsByTeams(ctx, teamIDs, foreignIDs)
	for _, r := range rawList {
		joinRequestsOut = append(joinRequestsOut, buildForYouJoinRequest(userID, r, pubNames, availByTeam))
	}
	return joinRequestsOut
}

func buildForYouJoinRequest(
	userID int64,
	r uiports.UIForYouJoinRequestRow,
	pubNames map[int64]domain.PublicAgentName,
	availByTeam map[int64]map[int64]string,
) ForYouJoinRequestJSON {
	own := r.OwnerUserID == nil || *r.OwnerUserID == userID
	who := r.AgentName
	agentOut := r.AgentName
	sCodeOut := r.SessionCode
	var ref string
	var pubSrc *string
	var ownerDisp *string
	if own {
		who = r.AgentName + "@" + r.MachineName
		ref = who
		if r.SessionCode != nil && *r.SessionCode != "" {
			ref = who + "#" + *r.SessionCode
		}
	} else if !domain.IsHumanAgentType(r.AgentType) && !domain.IsGuestAgentType(r.AgentType) {
		sCodeOut = nil
		pn, ok := pubNames[r.AgentID]
		if !ok {
			pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
				OwnerDisplayName: r.OwnerName,
				AgentType:        r.AgentType,
			})
		}
		who = pn.Name
		agentOut = pn.Name
		src := pn.Source
		pubSrc = &src
		if pn.Owner != "" {
			owner := pn.Owner
			ownerDisp = &owner
		}
		ref = domain.FormatPublicAgentRef(r.AgentID)
		if r.TeamID != nil && *r.TeamID > 0 {
			if avRef := availByTeam[*r.TeamID][r.AgentID]; avRef != "" {
				ref = avRef
			}
		}
	} else {
		ref = who
	}
	var repoOut *string
	if own && r.Repo != nil && *r.Repo != "" {
		repo := *r.Repo
		repoOut = &repo
	}
	return ForYouJoinRequestJSON{
		Agent:            agentOut,
		AgentType:        httpx.FormatAgentTypeV3(r.AgentType),
		External:         !own,
		ID:               r.ID,
		OwnerDisplayName: ownerDisp,
		PublicNameSource: pubSrc,
		Reason:           r.Reason,
		Ref:              ref,
		Repository:       repoOut,
		RequestedOn:      r.CreatedAt.UTC().Format(time.RFC3339Nano),
		SessionCode:      sCodeOut,
		SessionRole:      r.SessionRole,
		ThreadID:         r.ThreadID,
		ThreadSubject:    r.Subject,
		Who:              who,
	}
}
