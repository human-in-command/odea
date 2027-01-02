package ui

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// Both nil means untagged: domain.SpaceSetVisible keeps it visible, like a map item without
// those keys.
func projectAlertSpaceSet(a forYouProjectAlertJSON) domain.SpaceSet {
	var set domain.SpaceSet
	if a.Spaces != nil {
		set.Keys = *a.Spaces
	}
	if a.AllSpaces != nil {
		set.AllSpaces = *a.AllSpaces
	}
	return set
}

// Account-wide alerts carry no space tags and are never filtered; no-op without a filter.
func filterForYouByContext(payload *ForYouPayloadJSON, mode string) {
	if payload == nil || mode == "" || mode == domain.SpaceKeyAll {
		return
	}
	payload.Questions, _ = httpx.KeepVisibleCards(payload.Questions, mode)
	payload.Permissions, _ = httpx.KeepVisibleCards(payload.Permissions, mode)
	payload.JoinRequests, _ = httpx.KeepVisibleCards(payload.JoinRequests, mode)
	payload.PendingAgentInvites, _ = httpx.KeepVisibleCards(payload.PendingAgentInvites, mode)
	payload.GatewayProposals, _ = httpx.KeepVisibleCards(payload.GatewayProposals, mode)
	payload.UnapprovedRepositories, _ = httpx.KeepVisibleCards(payload.UnapprovedRepositories, mode)
	payload.Decks, _ = httpx.KeepVisibleCards(payload.Decks, mode)
	payload.Compactions, _ = httpx.KeepVisibleCards(payload.Compactions, mode)
	payload.AbandonedHandoffs, _ = httpx.KeepVisibleCards(payload.AbandonedHandoffs, mode)
	payload.LaunchRefusals, _ = httpx.KeepVisibleCards(payload.LaunchRefusals, mode)
	payload.ProjectAlerts = filterProjectAlertsBySpace(payload.ProjectAlerts, mode)
	payload.Documents, _ = httpx.KeepVisibleCards(payload.Documents, mode)
	payload.ContextSessions, _ = httpx.KeepVisibleCards(payload.ContextSessions, mode)
	payload.Threads, _ = httpx.KeepVisibleCards(payload.Threads, mode)
}

func filterProjectAlertsBySpace(items []forYouProjectAlertJSON, mode string) []forYouProjectAlertJSON {
	kept := make([]forYouProjectAlertJSON, 0, len(items))
	for _, a := range items {
		if domain.SpaceSetVisible(projectAlertSpaceSet(a), mode) {
			kept = append(kept, a)
		}
	}
	return kept
}

// Keeps a thread's silent-session groups visible under the filter, and within them the visible
// sessions; a group with none visible leaves too.
func filterSilentThreadsByContext(threads []silentThreadJSON, mode string) ([]silentThreadJSON, int) {
	kept := make([]silentThreadJSON, 0, len(threads))
	total := 0
	filtered := mode != "" && mode != domain.SpaceKeyAll
	for _, th := range threads {
		if filtered {
			if !domain.SpaceSetVisible(th.SpaceSet(), mode) {
				continue
			}
			visible, _ := httpx.KeepVisibleCards(th.Sessions, mode)
			if len(th.Sessions) > 0 && len(visible) == 0 {
				continue
			}
			th.Sessions = visible
		}
		kept = append(kept, th)
		total += len(th.Sessions)
	}
	return kept, total
}
