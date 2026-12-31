package ui

import "odea/server/internal/adapters/httpapi/httpx"

func filterOverviewSharing(payload *OverviewResponse, sessions []OverviewSession, threads []overviewThread, hiddenThreadIDs map[int64]bool, hiddenCodes map[string]bool, teamVisible map[int64]bool) {
	teamHidden := func(id int64) bool {
		v, known := teamVisible[id]
		return known && !v
	}
	payload.Liaisons = filterOverviewLiaisons(payload.Liaisons, hiddenCodes, teamHidden)
	for i := range sessions {
		if len(sessions[i].Liaisons) > 0 {
			kept := make([]overviewSessionLiaison, 0, len(sessions[i].Liaisons))
			for _, l := range sessions[i].Liaisons {
				if !teamHidden(l.ID) {
					kept = append(kept, l)
				}
			}
			if len(kept) != len(sessions[i].Liaisons) {
				sessions[i].Liaisons = kept
			}
		}
	}
	liaisons := payload.Liaisons
	teams := filterOverviewTeams(payload.Teams, hiddenThreadIDs, hiddenCodes, teamVisible)
	payload.Teams = teams
	keptOrgIDs := overviewKeptOrgIDs(teams, liaisons)
	filterOrgs := func(list []overviewOrg) []overviewOrg {
		return filterOverviewOrgs(list, teams, liaisons, keptOrgIDs)
	}
	payload.Organizations = filterOrgs(payload.Organizations)
	sh := payload.Sharing
	sh.Teams = filterOverviewTeams(sh.Teams, hiddenThreadIDs, hiddenCodes, teamVisible)
	sh.Organizations = filterOrgs(sh.Organizations)
	sh.Active = overviewSharingActive(liaisons, teams, threads)
	payload.Sharing = sh
}

func filterOverviewLiaisons(list []overviewLiaison, hiddenCodes map[string]bool, teamHidden func(int64) bool) []overviewLiaison {
	keptLiaisons := make([]overviewLiaison, 0, len(list))
	for _, l := range list {
		if teamHidden(l.Team.ID) {
			continue
		}
		if c := httpx.DerefStrPtr(l.SessionCode); c != "" && hiddenCodes[c] {
			continue
		}
		keptLiaisons = append(keptLiaisons, l)
	}
	return keptLiaisons
}

// teamVisible (shared with the Teams tab) decides when known; only without it does a team whose
// whole activity left go.
func filterOverviewTeams(list []overviewTeam, hiddenThreadIDs map[int64]bool, hiddenCodes map[string]bool, teamVisible map[int64]bool) []overviewTeam {
	teamHidden := func(id int64) bool {
		v, known := teamVisible[id]
		return known && !v
	}
	out := make([]overviewTeam, 0, len(list))
	for _, team := range list {
		if teamHidden(team.ID) {
			continue
		}
		agents := team.Agents
		shared := team.SharedThreads
		keptAgents := filterOverviewTeamAgents(agents, hiddenCodes)
		keptShared := filterOverviewSharedThreads(shared, hiddenThreadIDs)
		hadActivity := len(agents) > 0 || len(shared) > 0
		if teamVisible == nil && hadActivity && len(keptAgents) == 0 && len(keptShared) == 0 {
			continue
		}
		if len(keptAgents) == len(agents) && len(keptShared) == len(shared) {
			out = append(out, team)
			continue
		}
		c := team
		c.Agents = keptAgents
		c.SharedThreads = keptShared
		out = append(out, c)
	}
	return out
}

func filterOverviewTeamAgents(agents []overviewTeamAgent, hiddenCodes map[string]bool) []overviewTeamAgent {
	keptAgents := make([]overviewTeamAgent, 0, len(agents))
	for _, a := range agents {
		if c := httpx.DerefStrPtr(a.SessionCode); c == "" || !hiddenCodes[c] {
			keptAgents = append(keptAgents, a)
		}
	}
	return keptAgents
}

func filterOverviewSharedThreads(shared []overviewSharedThread, hiddenThreadIDs map[int64]bool) []overviewSharedThread {
	keptShared := make([]overviewSharedThread, 0, len(shared))
	for _, th := range shared {
		if !hiddenThreadIDs[th.ID] {
			keptShared = append(keptShared, th)
		}
	}
	return keptShared
}

func overviewKeptOrgIDs(teams []overviewTeam, liaisons []overviewLiaison) map[int64]bool {
	keptOrgIDs := make(map[int64]bool)
	for _, t := range teams {
		keptOrgIDs[t.OrganizationID] = true
	}
	for _, l := range liaisons {
		keptOrgIDs[l.Team.OrganizationID] = true
	}
	return keptOrgIDs
}

func filterOverviewOrgs(list []overviewOrg, teams []overviewTeam, liaisons []overviewLiaison, keptOrgIDs map[int64]bool) []overviewOrg {
	if len(teams) == 0 && len(liaisons) == 0 {
		return []overviewOrg{}
	}
	if len(keptOrgIDs) == 0 {
		return list
	}
	out := make([]overviewOrg, 0, len(list))
	for _, o := range list {
		if keptOrgIDs[o.ID] {
			out = append(out, o)
		}
	}
	return out
}

func overviewSharingActive(liaisons []overviewLiaison, teams []overviewTeam, threads []overviewThread) bool {
	active := len(liaisons) > 0
	for _, t := range teams {
		if active {
			break
		}
		if len(t.Agents) > 0 {
			active = true
		}
		for _, th := range t.SharedThreads {
			if openThreadState(string(th.State)) {
				active = true
			}
		}
	}
	for _, t := range threads {
		if !active && openThreadState(string(t.State)) && (t.Sharing != nil || t.TeamID != nil) {
			active = true
		}
	}
	return active
}
