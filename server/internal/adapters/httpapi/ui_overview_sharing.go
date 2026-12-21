package httpapi

import (
	"context"
	"sort"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type overviewAvailabilityRow struct {
	id               int64
	agentID          int64
	agentName        string
	agentType        string
	ownerUserID      int64
	ownerDisplayName string
	teamID           int64
	teamName         string
	orgID            int64
	orgName          string
	direction        string
	expiresAt        *time.Time
	liaisonSessionID *int64
	liaisonCode      *string
	liaisonRole      string
	liaisonEndedAt   *time.Time
}

type overviewSharedThreadSummary struct {
	id         int64
	subject    string
	visibility string
	state      string
}

type overviewSharingData struct {
	liaisonsBySession map[int64][]uiOverviewSessionLiaison
	topLevelLiaisons  []uiOverviewLiaison
	agentsByTeam      map[int64][]uiOverviewTeamAgent
}

// loadOverviewAvailabilities loads active availabilities visible to userID (owned by the user
// or belonging to a non-guest team the user is a member of). Private machine/repository fields
// are never selected or exposed.
func (rt *Router) loadOverviewAvailabilities(ctx context.Context, userID int64, now time.Time) overviewSharingData {
	out := overviewSharingData{
		liaisonsBySession: make(map[int64][]uiOverviewSessionLiaison),
		topLevelLiaisons:  make([]uiOverviewLiaison, 0),
		agentsByTeam:      make(map[int64][]uiOverviewTeamAgent),
	}
	if rt.deps.UI == nil || userID <= 0 {
		return out
	}

	rows, err := rt.deps.UI.ListOverviewAvailabilities(ctx, userID, now)
	if err != nil {
		return out
	}

	rawRows := make([]overviewAvailabilityRow, 0, len(rows))
	var foreignAgentIDs []int64
	var availTeamIDs []int64
	for _, av := range rows {
		r := overviewAvailabilityRow{
			id:               av.ID,
			agentID:          av.AgentID,
			agentName:        av.AgentName,
			agentType:        av.AgentType,
			ownerUserID:      av.OwnerUserID,
			ownerDisplayName: av.OwnerDisplayName,
			teamID:           av.TeamID,
			teamName:         av.TeamName,
			orgID:            av.OrgID,
			orgName:          av.OrgName,
			direction:        av.Direction,
			expiresAt:        av.ExpiresAt,
			liaisonSessionID: av.LiaisonSessionID,
			liaisonCode:      av.LiaisonCode,
			liaisonRole:      av.LiaisonRole,
			liaisonEndedAt:   av.LiaisonEndedAt,
		}
		if r.ownerUserID != userID && !domain.IsHumanAgentType(r.agentType) && !domain.IsGuestAgentType(r.agentType) {
			foreignAgentIDs = append(foreignAgentIDs, r.agentID)
		}
		availTeamIDs = append(availTeamIDs, r.teamID)
		rawRows = append(rawRows, r)
	}

	pubNames := rt.reads().ResolvePublicAgentNames(ctx, foreignAgentIDs, nil)
	teamTagsByID, tagErr := rt.reads().LoadTeamContextTagsByIDs(ctx, availTeamIDs)
	if tagErr != nil {
		if rt.deps.Logger != nil {
			rt.deps.Logger.ErrorContext(ctx, "load overview availability team context tags failed", "error", tagErr, "user_id", userID)
		}
		teamTagsByID = nil
	}

	seenSessTeam := make(map[[2]int64]struct{})
	for _, r := range rawRows {
		isMine := r.ownerUserID == userID
		openLiaison := r.liaisonSessionID != nil && r.liaisonEndedAt == nil
		listening := openLiaison && (r.direction == "listen" || r.direction == "both")
		opening := openLiaison && (r.direction == "open" || r.direction == "both")

		displayName := r.agentName
		var pubSrc *string
		sessCodeVal := r.liaisonCode
		if !isMine && !domain.IsHumanAgentType(r.agentType) && !domain.IsGuestAgentType(r.agentType) {
			sessCodeVal = nil
			if pn, ok := pubNames[r.agentID]; ok {
				displayName = pn.Name
				pubSrc = &pn.Source
			} else {
				pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: r.ownerDisplayName,
					AgentType:        r.agentType,
				})
				displayName = pn.Name
				pubSrc = &pn.Source
			}
		}

		if r.liaisonSessionID != nil {
			key := [2]int64{*r.liaisonSessionID, r.teamID}
			if _, dup := seenSessTeam[key]; !dup {
				seenSessTeam[key] = struct{}{}
				out.liaisonsBySession[*r.liaisonSessionID] = append(out.liaisonsBySession[*r.liaisonSessionID], uiOverviewSessionLiaison{
					ID:           r.teamID,
					Name:         r.teamName,
					Organization: r.orgName,
					ContextTags:  httpx.NonNilContextTags(teamTagsByID[r.teamID]),
				})
			}
		}

		var sessionRole *string
		if r.liaisonSessionID != nil {
			sessionRole = httpx.NullableStrPtr(r.liaisonRole)
		}

		liaisonEntry := uiOverviewLiaison{
			AvailabilityID:   r.id,
			AgentID:          r.agentID,
			AgentName:        displayName,
			AgentType:        r.agentType,
			OwnerDisplayName: r.ownerDisplayName,
			IsMine:           isMine,
			Team: uiOverviewLiaisonTeam{
				ID:             r.teamID,
				Name:           r.teamName,
				OrganizationID: r.orgID,
				Organization:   r.orgName,
				ContextTags:    httpx.NonNilContextTags(teamTagsByID[r.teamID]),
			},
			Direction:        r.direction,
			ExpiresAt:        httpx.NullableTimeStr(r.expiresAt),
			Listening:        listening,
			Opening:          opening,
			Open:             openLiaison,
			SessionID:        r.liaisonSessionID,
			SessionCode:      sessCodeVal,
			SessionRole:      sessionRole,
			PublicNameSource: pubSrc,
		}
		out.topLevelLiaisons = append(out.topLevelLiaisons, liaisonEntry)

		teamAgentEntry := uiOverviewTeamAgent{
			AvailabilityID:   r.id,
			Name:             displayName,
			AgentType:        r.agentType,
			OwnerDisplayName: r.ownerDisplayName,
			IsMine:           isMine,
			Direction:        r.direction,
			Listening:        listening,
			Opening:          opening,
			Open:             openLiaison,
			SessionCode:      sessCodeVal,
			ExpiresAt:        httpx.NullableTimeStr(r.expiresAt),
			PublicNameSource: pubSrc,
		}
		out.agentsByTeam[r.teamID] = append(out.agentsByTeam[r.teamID], teamAgentEntry)
	}

	return out
}

// loadOverviewSharingSummary builds lightweight organization and team sharing metadata for the
// Network view. Organizations and teams are populated only when the user has at least one
// non-default team or active sharing (an active availability or an open shared team thread).
func (rt *Router) loadOverviewSharingSummary(
	ctx context.Context,
	userID int64,
	avail overviewSharingData,
	sharedThreadsByTeam map[int64][]overviewSharedThreadSummary,
) (sharingOut uiOverviewSharing, orgsOut []uiOverviewOrg, teamsOut []uiOverviewTeam) {
	orgsOut = make([]uiOverviewOrg, 0)
	teamsOut = make([]uiOverviewTeam, 0)
	hasActiveSharing := len(avail.topLevelLiaisons) > 0 || len(sharedThreadsByTeam) > 0
	sharingOut = uiOverviewSharing{
		Active:        hasActiveSharing,
		Organizations: orgsOut,
		Teams:         teamsOut,
	}
	if rt.deps.UI == nil || userID <= 0 {
		return sharingOut, orgsOut, teamsOut
	}

	type teamInfo struct {
		id        int64
		name      string
		isDefault bool
		orgID     int64
		orgName   string
	}
	var allTeams []teamInfo
	teamSeen := make(map[int64]struct{})
	hasNonDefaultTeam := false

	if rows, err := rt.deps.UI.ListOverviewUserTeams(ctx, userID); err == nil {
		for _, row := range rows {
			ti := teamInfo{
				id:        row.ID,
				name:      row.Name,
				isDefault: row.IsDefault,
				orgID:     row.OrgID,
				orgName:   row.OrgName,
			}
			allTeams = append(allTeams, ti)
			teamSeen[ti.id] = struct{}{}
			if !ti.isDefault {
				hasNonDefaultTeam = true
			}
		}
	}

	// Only expose organization and team metadata when the user has a non-default team or active sharing.
	if !hasNonDefaultTeam && !hasActiveSharing {
		return sharingOut, orgsOut, teamsOut
	}

	// Select teams that are non-default or carry active sharing (lent agents or shared threads).
	var relevantTeams []teamInfo
	teamIDs := make([]int64, 0, len(allTeams))
	orgIDSet := make(map[int64]struct{})
	for _, ti := range allTeams {
		hasTeamSharing := len(avail.agentsByTeam[ti.id]) > 0 || len(sharedThreadsByTeam[ti.id]) > 0
		if !ti.isDefault || hasTeamSharing {
			relevantTeams = append(relevantTeams, ti)
			teamIDs = append(teamIDs, ti.id)
			orgIDSet[ti.orgID] = struct{}{}
		}
	}

	// Include any team referenced by an owned availability even if not listed above.
	for _, raw := range avail.topLevelLiaisons {
		tObj := raw.Team
		tid := tObj.ID
		if tid <= 0 {
			continue
		}
		if _, ok := teamSeen[tid]; !ok {
			teamSeen[tid] = struct{}{}
			ti := teamInfo{id: tid, name: tObj.Name, isDefault: false, orgID: tObj.OrganizationID, orgName: tObj.Organization}
			relevantTeams = append(relevantTeams, ti)
			teamIDs = append(teamIDs, tid)
			if tObj.OrganizationID > 0 {
				orgIDSet[tObj.OrganizationID] = struct{}{}
			}
		}
	}

	if len(teamIDs) == 0 {
		return sharingOut, orgsOut, teamsOut
	}

	membersByTeam := make(map[int64][]uiOverviewTeamMember, len(teamIDs))
	if rows, err := rt.deps.UI.ListOverviewTeamMembers(ctx, teamIDs); err == nil {
		for _, row := range rows {
			membersByTeam[row.TeamID] = append(membersByTeam[row.TeamID], uiOverviewTeamMember{
				UserID:      row.UserID,
				DisplayName: row.DisplayName,
				HasMachine:  row.HasMachine,
				IsMe:        row.UserID == userID,
			})
		}
	}

	// Attach human presence and latest message timestamps to every teammate entry.
	{
		var memberIDs []int64
		seenMember := make(map[int64]struct{})
		for _, list := range membersByTeam {
			for _, m := range list {
				if _, dup := seenMember[m.UserID]; !dup {
					seenMember[m.UserID] = struct{}{}
					memberIDs = append(memberIDs, m.UserID)
				}
			}
		}
		pres := rt.reads().PresenceForUsers(ctx, memberIDs)
		lastMsgs := rt.reads().LastMessageForUsers(ctx, userID, memberIDs, 0)
		now := rt.deps.Clock.Now().UTC()
		for _, list := range membersByTeam {
			for i := range list {
				m := &list[i]
				m.Presence = pres[m.UserID]
				var lmPtr *time.Time
				if at, hasMsg := lastMsgs[m.UserID]; hasMsg {
					lmPtr = &at
				}
				lmAt, lmSince := httpx.FormatLastMessageFields(lmPtr, now)
				m.LastMessageAt = lmAt
				m.LastMessageSinceS = lmSince
			}
		}
	}

	orgIDs := make([]int64, 0, len(orgIDSet))
	for oid := range orgIDSet {
		orgIDs = append(orgIDs, oid)
	}
	sort.Slice(orgIDs, func(i, j int) bool { return orgIDs[i] < orgIDs[j] })

	if len(orgIDs) > 0 {
		if rows, err := rt.deps.UI.ListOverviewOrgCounts(ctx, orgIDs); err == nil {
			for _, row := range rows {
				orgsOut = append(orgsOut, uiOverviewOrg{
					ID:          row.ID,
					Name:        row.Name,
					MemberCount: row.MemberCount,
					TeamCount:   row.TeamCount,
				})
			}
		}
	}

	summaryTeamTags, tagErr := rt.reads().LoadTeamContextTagsByIDs(ctx, teamIDs)
	if tagErr != nil {
		if rt.deps.Logger != nil {
			rt.deps.Logger.ErrorContext(ctx, "load overview sharing team context tags failed", "error", tagErr, "user_id", userID)
		}
		summaryTeamTags = nil
	}

	for _, ti := range relevantTeams {
		members := membersByTeam[ti.id]
		if members == nil {
			members = make([]uiOverviewTeamMember, 0)
		}
		agents := avail.agentsByTeam[ti.id]
		if agents == nil {
			agents = make([]uiOverviewTeamAgent, 0)
		}
		rawThreads := sharedThreadsByTeam[ti.id]
		thOut := make([]uiOverviewSharedThread, 0, len(rawThreads))
		for _, th := range rawThreads {
			thOut = append(thOut, uiOverviewSharedThread{
				ID:         th.id,
				Subject:    th.subject,
				Visibility: th.visibility,
				State:      domain.ThreadState(th.state),
			})
		}
		teamsOut = append(teamsOut, uiOverviewTeam{
			ID:             ti.id,
			Name:           ti.name,
			OrganizationID: ti.orgID,
			Organization:   ti.orgName,
			IsDefault:      ti.isDefault,
			ContextTags:    httpx.NonNilContextTags(summaryTeamTags[ti.id]),
			Members:        members,
			Agents:         agents,
			SharedThreads:  thOut,
		})
	}

	sharingOut = uiOverviewSharing{
		Active:        hasActiveSharing,
		Organizations: orgsOut,
		Teams:         teamsOut,
	}
	return sharingOut, orgsOut, teamsOut
}
