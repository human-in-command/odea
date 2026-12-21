package httpapi

import (
	"context"

	"odea/server/internal/domain"
)

// teamsVisibleUnder reports, for each team id, whether the team stays under the Work /
// Personal filter `mode` (`domain.TeamContextVisible`): it is judged on its threads (closed
// ones included; archived ones left out) and on the availabilities of the user's own agents,
// resolved to their project. The Teams tab (/ui/people) and the Network view (/ui/overview)
// share it, so both screens agree. Without a filter, or on a read error, every team stays.
func (rt *Router) teamsVisibleUnder(ctx context.Context, userID int64, teamIDs []int64, mode string) map[int64]bool {
	out := make(map[int64]bool, len(teamIDs))
	for _, id := range teamIDs {
		out[id] = true
	}
	if mode == "" || mode == domain.SpaceKeyAll || rt.deps.UI == nil || userID <= 0 || len(teamIDs) == 0 {
		return out
	}

	threadsOf := make(map[int64][]int64)
	tids := make([]int64, 0)
	teamThreads, err := rt.deps.UI.ListTeamThreadRefs(ctx, teamIDs)
	if err != nil {
		return out
	}
	for _, ref := range teamThreads {
		threadsOf[ref.TeamID] = append(threadsOf[ref.TeamID], ref.ThreadID)
		tids = append(tids, ref.ThreadID)
	}
	idx := rt.loadProjectIndex(ctx, userID)
	contexts := rt.reads().LoadThreadContextsWith(ctx, userID, tids, idx)

	availOf := make(map[int64][]domain.SpaceSet)
	avails, err := rt.deps.UI.ListUserTeamAvailabilities(ctx, teamIDs, userID)
	if err != nil {
		return out
	}
	for _, av := range avails {
		var set domain.SpaceSet
		if p, ok := idx.Resolve(domain.SessionProjectInput{AgentRepo: av.Repo, MachineID: av.MachineID}); ok {
			set = domain.SpaceSet{Keys: domain.UnionSpaceKeys([][]string{p.Spaces}), AllSpaces: p.AllSpaces}
		}
		availOf[av.TeamID] = append(availOf[av.TeamID], set)
	}

	for _, id := range teamIDs {
		threadSets := make([]domain.SpaceSet, 0, len(threadsOf[id]))
		for _, tid := range threadsOf[id] {
			threadSets = append(threadSets, contexts[tid].Spaces)
		}
		out[id] = domain.TeamSpaceVisible(threadSets, availOf[id], mode)
	}
	return out
}

// filterPeopleByContext drops from each organization of a /ui/people payload the cards of
// the teams hidden under the filter. The default team, which holds everyone, always stays;
// members and invitations are access management and are never filtered. No-op without a
// filter.
func filterPeopleByContext(orgs []uiPeopleOrgEntry, teamVisible map[int64]bool) {
	if teamVisible == nil {
		return
	}
	for i, o := range orgs {
		org, ok := o.(uiPeopleOrg)
		if !ok {
			continue
		}
		kept := make([]uiPeopleTeam, 0, len(org.Teams))
		for _, t := range org.Teams {
			// The default team holds everyone: it always stays.
			if t.IsDefault {
				kept = append(kept, t)
				continue
			}
			v, known := teamVisible[t.ID]
			if !known || v {
				kept = append(kept, t)
			}
		}
		if len(kept) != len(org.Teams) {
			org.Teams = kept
			orgs[i] = org
		}
	}
}

// peopleTeamIDs lists the team ids of a /ui/people payload.
func peopleTeamIDs(orgs []uiPeopleOrgEntry) []int64 {
	ids := make([]int64, 0)
	for _, o := range orgs {
		if org, ok := o.(uiPeopleOrg); ok {
			for _, t := range org.Teams {
				ids = append(ids, t.ID)
			}
		}
	}
	return ids
}

// overviewTeamIDs lists the team ids an overview payload refers to (teams, sharing teams,
// liaisons).
func overviewTeamIDs(payload *uiOverviewResponse) []int64 {
	seen := make(map[int64]bool)
	ids := make([]int64, 0)
	add := func(id int64) {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, t := range payload.Teams {
		add(t.ID)
	}
	for _, t := range payload.Sharing.Teams {
		add(t.ID)
	}
	for _, l := range payload.Liaisons {
		add(l.Team.ID)
	}
	return ids
}

// filterLaunchOffersByContext drops from launch offers the repositories of the other
// context's projects (`repositories` and `repository_details`, which share their items).
// `keepRepo`: a repository the caller already chose (prefilled from a project), kept under any
// filter. A thread's own launch read (/ui/threads/{id}/launch) is never filtered. No-op
// without a filter.
func filterLaunchOffersByContext(offers []launchOfferJSON, mode, keepRepo string) {
	if mode == "" || mode == domain.SpaceKeyAll {
		return
	}
	keep := func(repo launchRepoJSON) bool {
		if keepRepo != "" && repo.Name == keepRepo {
			return true
		}
		return domain.SpaceSetVisible(domain.SpaceSet{Keys: repo.Spaces, AllSpaces: repo.AllSpaces}, mode)
	}
	for i := range offers {
		kept := make([]launchRepoJSON, 0, len(offers[i].Repositories))
		for _, repo := range offers[i].Repositories {
			if keep(repo) {
				kept = append(kept, repo)
			}
		}
		offers[i].Repositories = kept
		offers[i].RepositoryDetails = kept
	}
}
