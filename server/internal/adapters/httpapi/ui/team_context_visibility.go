package ui

import (
	"context"
	"log/slog"
	uiapp "odea/server/internal/app/ui"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Whether each team stays under the Work/Personal filter, judged on its threads and its agents'
// availabilities; the Teams tab and the Network view share it. A failed read hides what it
// cannot place under a filter.
func (h *Handler) teamsVisibleUnder(ctx context.Context, userID int64, teamIDs []int64, mode string) (map[int64]bool, []apiv3.UnreadPart) {
	out := make(map[int64]bool, len(teamIDs))
	for _, id := range teamIDs {
		out[id] = true
	}
	if mode == "" || mode == domain.SpaceKeyAll || h.deps.UI == nil || userID <= 0 || len(teamIDs) == 0 {
		return out, nil
	}
	unread := uiapp.NewUnreadParts(h.deps.Logger)

	threadsOf := make(map[int64][]int64)
	tids := make([]int64, 0)
	teamThreads, err := h.deps.UI.ListTeamThreadRefs(ctx, teamIDs)
	if err != nil {
		slog.WarnContext(ctx, "team threads could not be read", "error", err)
		return unreadableVisibility(out, mode), nil
	}
	for _, ref := range teamThreads {
		threadsOf[ref.TeamID] = append(threadsOf[ref.TeamID], ref.ThreadID)
		tids = append(tids, ref.ThreadID)
	}
	idx, idxErr := h.LoadProjectIndex(ctx, userID)
	unread.Read(ctx, apiv3.UnreadPartProjectIndex, idxErr)
	contexts := h.reads().LoadThreadContextsWith(ctx, userID, tids, idx, idxErr)
	for _, c := range contexts {
		unread.Add(c.Unread...)
	}

	availOf := make(map[int64][]domain.SpaceSet)
	avails, err := h.deps.UI.ListUserTeamAvailabilities(ctx, teamIDs, userID)
	availsUnreadable := err != nil
	if availsUnreadable {
		slog.WarnContext(ctx, "team availabilities could not be read", "error", err)
	}
	for _, av := range avails {
		var set domain.SpaceSet
		if idxErr != nil {
			// an unreadable project hides the team under a space filter, never shows it by default
			set = domain.SpaceSet{Unreadable: true}
		} else if p, ok := idx.Resolve(domain.SessionProjectInput{AgentRepo: av.Repo, MachineID: av.MachineID}); ok {
			set = domain.SpaceSet{Keys: domain.UnionSpaceKeys([][]string{p.Spaces}), AllSpaces: p.AllSpaces}
		}
		availOf[av.TeamID] = append(availOf[av.TeamID], set)
	}

	for _, id := range teamIDs {
		threadSets := make([]domain.SpaceSet, 0, len(threadsOf[id]))
		for _, tid := range threadsOf[id] {
			threadSets = append(threadSets, contexts[tid].Spaces)
		}
		availSets := availOf[id]
		if availsUnreadable {
			availSets = append(availSets, domain.SpaceSet{Unreadable: true})
		}
		out[id] = domain.TeamSpaceVisible(threadSets, availSets, mode)
	}
	return out, unread.List()
}

func unreadableVisibility(out map[int64]bool, mode string) map[int64]bool {
	visible := domain.SpaceSetVisible(domain.SpaceSet{Unreadable: true}, mode)
	for id := range out {
		out[id] = visible
	}
	return out
}

// Drops hidden teams' cards from each organization; the default team always stays, and members
// and invitations are never filtered.
func filterPeopleByContext(orgs []peopleOrgEntry, teamVisible map[int64]bool) {
	if teamVisible == nil {
		return
	}
	for i, o := range orgs {
		org, ok := o.(peopleOrg)
		if !ok {
			continue
		}
		kept := make([]peopleTeam, 0, len(org.Teams))
		for _, t := range org.Teams {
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

func peopleTeamIDs(orgs []peopleOrgEntry) []int64 {
	ids := make([]int64, 0)
	for _, o := range orgs {
		if org, ok := o.(peopleOrg); ok {
			for _, t := range org.Teams {
				ids = append(ids, t.ID)
			}
		}
	}
	return ids
}

func overviewTeamIDs(payload *OverviewResponse) []int64 {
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
