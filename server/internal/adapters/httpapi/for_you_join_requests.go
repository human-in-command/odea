package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// forYouJoinRequestJSON is an unresolved entry request shown in For You.
// External, owner_display_name, and public_name_source are absent when unset;
// repository, session_code, and session_role serialize as null when unset.
type forYouJoinRequestJSON struct {
	forYouSpaces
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

func (j *forYouJoinRequestJSON) threadID() int64 { return j.ThreadID }

func (rt *Router) loadForYouJoinRequests(ctx context.Context, userID int64, now time.Time) []forYouJoinRequestJSON {
	joinRequestsOut := make([]forYouJoinRequestJSON, 0)
	if rt.deps.UI == nil {
		return joinRequestsOut
	}
	rawList, err := rt.deps.UI.ListForYouJoinRequests(ctx, userID, now.Add(-48*time.Hour))
	if err != nil {
		return joinRequestsOut
	}
	var foreignIDs []int64
	for _, r := range rawList {
		own := r.OwnerUserID == nil || *r.OwnerUserID == userID
		if !own && !domain.IsHumanAgentType(r.AgentType) && !domain.IsGuestAgentType(r.AgentType) {
			foreignIDs = append(foreignIDs, r.AgentID)
		}
	}
	pubNames := rt.resolvePublicAgentNames(ctx, foreignIDs, nil)
	availByTeam := make(map[int64]map[int64]string)
	for _, r := range rawList {
		joinRequestsOut = append(joinRequestsOut, rt.buildForYouJoinRequest(ctx, userID, r, pubNames, foreignIDs, availByTeam))
	}
	return joinRequestsOut
}

func (rt *Router) buildForYouJoinRequest(
	ctx context.Context,
	userID int64,
	r ports.UIForYouJoinRequestRow,
	pubNames map[int64]domain.PublicAgentName,
	foreignIDs []int64,
	availByTeam map[int64]map[int64]string,
) forYouJoinRequestJSON {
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
			refs, loaded := availByTeam[*r.TeamID]
			if !loaded {
				refs = rt.lookupAgentAvailabilityRefs(ctx, *r.TeamID, foreignIDs)
				availByTeam[*r.TeamID] = refs
			}
			if avRef := refs[r.AgentID]; avRef != "" {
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
	return forYouJoinRequestJSON{
		Agent:            agentOut,
		AgentType:        formatAgentTypeV3(r.AgentType),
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
