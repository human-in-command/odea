package ui

import (
	"context"
	"sort"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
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
	liaisonsBySession map[int64][]overviewSessionLiaison
	topLevelLiaisons  []overviewLiaison
	agentsByTeam      map[int64][]overviewTeamAgent
}

type overviewTeamInfo struct {
	id        int64
	name      string
	isDefault bool
	orgID     int64
	orgName   string
}

// loadOverviewAvailabilities loads active availabilities visible to userID (owned by the user
// or belonging to a non-guest team the user is a member of). Private machine/repository fields
// are never selected or exposed.
func (h *Handler) loadOverviewAvailabilities(ctx context.Context, userID int64, now time.Time, reqCache *overviewReadCache) overviewSharingData {
	out := overviewSharingData{
		liaisonsBySession: make(map[int64][]overviewSessionLiaison),
		topLevelLiaisons:  make([]overviewLiaison, 0),
		agentsByTeam:      make(map[int64][]overviewTeamAgent),
	}
	if h.deps.UI == nil || userID <= 0 {
		return out
	}

	rows, err := h.deps.UI.ListOverviewAvailabilities(ctx, userID, now)
	if err != nil {
		return out
	}

	for _, row := range rows {
		reqCache.seedTeamTags(row.TeamID, row.TeamContextTags)
	}
	rawRows, foreignAgentIDs, availTeamIDs := convertOverviewAvailabilityRows(rows, userID)
	pubNames := h.reads().ResolvePublicAgentNames(ctx, foreignAgentIDs, nil)
	var (
		teamTagsByID map[int64][]string
		tagErr       error
	)
	if reqCache != nil {
		teamTagsByID, tagErr = reqCache.loadTeamTags(ctx, h, availTeamIDs)
	} else {
		teamTagsByID, tagErr = h.reads().LoadTeamContextTagsByIDs(ctx, availTeamIDs)
	}
	if tagErr != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.ErrorContext(ctx, "load overview availability team context tags failed", "error", tagErr, "user_id", userID)
		}
		teamTagsByID = nil
	}

	populateOverviewAvailabilities(&out, rawRows, userID, pubNames, teamTagsByID)
	return out
}

func convertOverviewAvailabilityRows(rows []uiports.UIOverviewAvailabilityRow, userID int64) ([]overviewAvailabilityRow, []int64, []int64) {
	rawRows := make([]overviewAvailabilityRow, 0, len(rows))
	var foreignAgentIDs, availTeamIDs []int64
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
	return rawRows, foreignAgentIDs, availTeamIDs
}

func resolveAvailabilityDisplay(r overviewAvailabilityRow, isMine bool, pubNames map[int64]domain.PublicAgentName) (string, *string, *string) {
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
	return displayName, pubSrc, sessCodeVal
}

func populateOverviewAvailabilities(
	out *overviewSharingData,
	rawRows []overviewAvailabilityRow,
	userID int64,
	pubNames map[int64]domain.PublicAgentName,
	teamTagsByID map[int64][]string,
) {
	seenSessTeam := make(map[[2]int64]struct{})
	for _, r := range rawRows {
		isMine := r.ownerUserID == userID
		openLiaison := r.liaisonSessionID != nil && r.liaisonEndedAt == nil
		listening := openLiaison && (r.direction == "listen" || r.direction == "both")
		opening := openLiaison && (r.direction == "open" || r.direction == "both")
		displayName, pubSrc, sessCodeVal := resolveAvailabilityDisplay(r, isMine, pubNames)

		if r.liaisonSessionID != nil {
			key := [2]int64{*r.liaisonSessionID, r.teamID}
			if _, dup := seenSessTeam[key]; !dup {
				seenSessTeam[key] = struct{}{}
				out.liaisonsBySession[*r.liaisonSessionID] = append(out.liaisonsBySession[*r.liaisonSessionID], overviewSessionLiaison{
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

		out.topLevelLiaisons = append(out.topLevelLiaisons, overviewLiaison{
			AvailabilityID:   r.id,
			AgentID:          r.agentID,
			AgentName:        displayName,
			AgentType:        r.agentType,
			OwnerDisplayName: r.ownerDisplayName,
			IsMine:           isMine,
			Team: overviewLiaisonTeam{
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
		})

		out.agentsByTeam[r.teamID] = append(out.agentsByTeam[r.teamID], overviewTeamAgent{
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
		})
	}
}

// loadOverviewSharingSummary builds lightweight organization and team sharing metadata for the
// Network view. Organizations and teams are populated only when the user has at least one
// non-default team or active sharing (an active availability or an open shared team thread).
func (h *Handler) loadOverviewSharingSummary(
	ctx context.Context,
	userID int64,
	avail overviewSharingData,
	sharedThreadsByTeam map[int64][]overviewSharedThreadSummary,
	reqCache *overviewReadCache,
) (sharingOut overviewSharing, orgsOut []overviewOrg, teamsOut []overviewTeam) {
	orgsOut = make([]overviewOrg, 0)
	teamsOut = make([]overviewTeam, 0)
	hasActiveSharing := len(avail.topLevelLiaisons) > 0 || len(sharedThreadsByTeam) > 0
	sharingOut = overviewSharing{
		Active:        hasActiveSharing,
		Organizations: orgsOut,
		Teams:         teamsOut,
	}
	if h.deps.UI == nil || userID <= 0 {
		return sharingOut, orgsOut, teamsOut
	}

	relevantTeams, teamIDs, orgIDs, expose := h.collectRelevantOverviewTeams(ctx, userID, avail, sharedThreadsByTeam, hasActiveSharing, reqCache)
	if !expose || len(teamIDs) == 0 {
		return sharingOut, orgsOut, teamsOut
	}

	membersByTeam := h.loadOverviewTeamMembersWithPresence(ctx, userID, teamIDs, reqCache)
	orgsOut = h.loadOverviewSharingOrgs(ctx, orgIDs, reqCache)
	summaryTeamTags := h.loadOverviewSharingTeamTags(ctx, userID, teamIDs, reqCache)
	teamsOut = buildOverviewTeamsList(relevantTeams, membersByTeam, avail.agentsByTeam, sharedThreadsByTeam, summaryTeamTags)

	sharingOut = overviewSharing{
		Active:        hasActiveSharing,
		Organizations: orgsOut,
		Teams:         teamsOut,
	}
	return sharingOut, orgsOut, teamsOut
}

func (h *Handler) collectRelevantOverviewTeams(
	ctx context.Context,
	userID int64,
	avail overviewSharingData,
	sharedThreadsByTeam map[int64][]overviewSharedThreadSummary,
	hasActiveSharing bool,
	reqCache *overviewReadCache,
) ([]overviewTeamInfo, []int64, []int64, bool) {
	var allTeams []overviewTeamInfo
	teamSeen := make(map[int64]struct{})
	hasNonDefaultTeam := false

	rows, err := h.deps.UI.ListOverviewUserTeams(ctx, userID)
	reqCache.fail(err)
	if err == nil {
		for _, row := range rows {
			reqCache.seedTeamTags(row.ID, row.TeamContextTags)
			ti := overviewTeamInfo{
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

	if !hasNonDefaultTeam && !hasActiveSharing {
		return nil, nil, nil, false
	}

	var relevantTeams []overviewTeamInfo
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

	for _, raw := range avail.topLevelLiaisons {
		tObj := raw.Team
		tid := tObj.ID
		if tid <= 0 {
			continue
		}
		if _, ok := teamSeen[tid]; !ok {
			teamSeen[tid] = struct{}{}
			ti := overviewTeamInfo{id: tid, name: tObj.Name, isDefault: false, orgID: tObj.OrganizationID, orgName: tObj.Organization}
			relevantTeams = append(relevantTeams, ti)
			teamIDs = append(teamIDs, tid)
			if tObj.OrganizationID > 0 {
				orgIDSet[tObj.OrganizationID] = struct{}{}
			}
		}
	}

	orgIDs := make([]int64, 0, len(orgIDSet))
	for oid := range orgIDSet {
		orgIDs = append(orgIDs, oid)
	}
	sort.Slice(orgIDs, func(i, j int) bool { return orgIDs[i] < orgIDs[j] })
	return relevantTeams, teamIDs, orgIDs, true
}

func (h *Handler) loadOverviewTeamMembersWithPresence(ctx context.Context, userID int64, teamIDs []int64, reqCache *overviewReadCache) map[int64][]overviewTeamMember {
	membersByTeam := make(map[int64][]overviewTeamMember, len(teamIDs))
	rows, err := h.deps.UI.ListOverviewTeamMembers(ctx, teamIDs)
	reqCache.fail(err)
	if err == nil {
		for _, row := range rows {
			membersByTeam[row.TeamID] = append(membersByTeam[row.TeamID], overviewTeamMember{
				UserID:      row.UserID,
				DisplayName: row.DisplayName,
				HasMachine:  row.HasMachine,
				IsMe:        row.UserID == userID,
			})
		}
	}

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
	var pres map[int64]*httpx.UiUserPresence
	if reqCache != nil {
		pres = reqCache.loadUserPresence(ctx, h, memberIDs)
	} else {
		pres = h.reads().PresenceForUsers(ctx, memberIDs)
	}
	lastMsgs := h.reads().LastMessageForUsers(ctx, userID, memberIDs, 0)
	now := h.deps.Clock.Now().UTC()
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
	return membersByTeam
}

func (h *Handler) loadOverviewSharingOrgs(ctx context.Context, orgIDs []int64, reqCache *overviewReadCache) []overviewOrg {
	orgsOut := make([]overviewOrg, 0, len(orgIDs))
	if len(orgIDs) == 0 {
		return orgsOut
	}
	rows, err := h.deps.UI.ListOverviewOrgCounts(ctx, orgIDs)
	reqCache.fail(err)
	if err == nil {
		for _, row := range rows {
			orgsOut = append(orgsOut, overviewOrg{
				ID:          row.ID,
				Name:        row.Name,
				MemberCount: row.MemberCount,
				TeamCount:   row.TeamCount,
			})
		}
	}
	return orgsOut
}

func (h *Handler) loadOverviewSharingTeamTags(ctx context.Context, userID int64, teamIDs []int64, reqCache *overviewReadCache) map[int64][]string {
	var (
		tags map[int64][]string
		err  error
	)
	if reqCache != nil {
		tags, err = reqCache.loadTeamTags(ctx, h, teamIDs)
	} else {
		tags, err = h.reads().LoadTeamContextTagsByIDs(ctx, teamIDs)
	}
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.ErrorContext(ctx, "load overview sharing team context tags failed", "error", err, "user_id", userID)
		}
		return nil
	}
	return tags
}

func buildOverviewTeamsList(
	relevantTeams []overviewTeamInfo,
	membersByTeam map[int64][]overviewTeamMember,
	agentsByTeam map[int64][]overviewTeamAgent,
	sharedThreadsByTeam map[int64][]overviewSharedThreadSummary,
	summaryTeamTags map[int64][]string,
) []overviewTeam {
	teamsOut := make([]overviewTeam, 0, len(relevantTeams))
	for _, ti := range relevantTeams {
		members := membersByTeam[ti.id]
		if members == nil {
			members = make([]overviewTeamMember, 0)
		}
		agents := agentsByTeam[ti.id]
		if agents == nil {
			agents = make([]overviewTeamAgent, 0)
		}
		rawThreads := sharedThreadsByTeam[ti.id]
		thOut := make([]overviewSharedThread, 0, len(rawThreads))
		for _, th := range rawThreads {
			thOut = append(thOut, overviewSharedThread{
				ID:         th.id,
				Subject:    th.subject,
				Visibility: th.visibility,
				State:      domain.ThreadState(th.state),
			})
		}
		teamsOut = append(teamsOut, overviewTeam{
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
	return teamsOut
}
