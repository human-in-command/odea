package session

import (
	"context"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

const pulseWakeupSummaryMaxRunes = 160

func (h *Handler) assemblePulseScheduledWakeups(
	ctx context.Context,
	actor domain.Actor,
	contextMode string,
	scope apiv3.PulseScope,
	projectFilter string,
	threadID int64,
	now time.Time,
	built pulseBuiltState,
	treeRes domain.PulseTreeResult,
	unread *sessionapp.UnreadParts,
) []apiv3.PulseScheduledWakeup {
	if h.deps.Sessions == nil || !actor.IsAuthenticated() || h.deps.ListVisibleThreadIDs == nil {
		return nil
	}
	if actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator {
		return nil
	}
	visibleIDs, err := h.deps.ListVisibleThreadIDs(ctx, actor)
	if !unread.Read(ctx, apiv3.UnreadPartScheduledWakeups, err) || len(visibleIDs) == 0 {
		return nil
	}
	if threadID > 0 {
		found := false
		for _, id := range visibleIDs {
			if id == threadID {
				found = true
				break
			}
		}
		if !found {
			return nil
		}
		visibleIDs = []int64{threadID}
	}
	rows, err := h.deps.Sessions.ListPulseScheduledWakeups(ctx, actor, visibleIDs)
	if !unread.Read(ctx, apiv3.UnreadPartScheduledWakeups, err) || len(rows) == 0 {
		return nil
	}

	needContext := contextMode != domain.SpaceKeyAll ||
		scope == apiv3.PulseScopeProject ||
		(scope == apiv3.PulseScopeDefault && threadID == 0 && treeRes.Filtered)

	var tctx map[int64]httpx.ThreadContext
	if needContext && h.reads() != nil {
		threadIDs := collectPulseWakeupThreadIDs(rows)
		tctx = h.reads().LoadThreadContexts(ctx, actor.UserID, threadIDs)
	}

	filtered := filterPulseScheduledWakeups(rows, contextMode, scope, projectFilter, threadID, built, treeRes, tctx)
	if len(filtered) == 0 {
		return nil
	}

	pubNames := h.resolvePulseWakeupForeignNames(ctx, actor.UserID, filtered)
	out := make([]apiv3.PulseScheduledWakeup, 0, len(filtered))
	for _, row := range filtered {
		out = append(out, buildPulseScheduledWakeupJSON(row, actor.UserID, now, h.deps.Location, pubNames))
	}
	return out
}

func collectPulseWakeupThreadIDs(rows []sessionports.PulseScheduledWakeupRow) []int64 {
	seen := make(map[int64]bool, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.ThreadID > 0 && !seen[r.ThreadID] {
			seen[r.ThreadID] = true
			ids = append(ids, r.ThreadID)
		}
	}
	return ids
}

func filterPulseScheduledWakeups(
	rows []sessionports.PulseScheduledWakeupRow,
	contextMode string,
	scope apiv3.PulseScope,
	projectFilter string,
	threadID int64,
	built pulseBuiltState,
	treeRes domain.PulseTreeResult,
	tctx map[int64]httpx.ThreadContext,
) []sessionports.PulseScheduledWakeupRow {
	filterByProject, target, targetKey := resolvePulseWakeupProjectTarget(scope, projectFilter, threadID, built, treeRes)
	out := make([]sessionports.PulseScheduledWakeupRow, 0, len(rows))
	for _, row := range rows {
		if contextMode != domain.SpaceKeyAll && tctx != nil {
			if !domain.SpaceSetVisible(tctx[row.ThreadID].Spaces, contextMode) {
				continue
			}
		}
		if filterByProject {
			if tctx == nil || !pulseThreadMatchesProject(tctx[row.ThreadID].Projects, target, targetKey) {
				continue
			}
		}
		out = append(out, row)
	}
	return out
}

func resolvePulseWakeupProjectTarget(
	scope apiv3.PulseScope,
	projectFilter string,
	threadID int64,
	built pulseBuiltState,
	treeRes domain.PulseTreeResult,
) (bool, string, string) {
	switch scope {
	case apiv3.PulseScopeAll:
		return false, "", ""
	case apiv3.PulseScopeProject:
		target := strings.TrimSpace(projectFilter)
		if target == "" {
			return false, "", ""
		}
		return true, target, ""
	default:
		if threadID > 0 || !treeRes.Filtered {
			return false, "", ""
		}
		return true, strings.TrimSpace(built.callerProject.DisplayName), strings.TrimSpace(built.callerProject.CanonicalKey)
	}
}

func pulseThreadMatchesProject(projects []string, target, targetKey string) bool {
	targetSlug := domain.NormalizeRepoSlug(target)
	for _, proj := range projects {
		trimmed := strings.TrimSpace(proj)
		if trimmed == "" {
			continue
		}
		if targetKey != "" && strings.EqualFold(trimmed, targetKey) {
			return true
		}
		if target != "" && strings.EqualFold(trimmed, target) {
			return true
		}
		if targetSlug != "" && domain.NormalizeRepoSlug(trimmed) == targetSlug {
			return true
		}
	}
	return false
}

func (h *Handler) resolvePulseWakeupForeignNames(
	ctx context.Context,
	viewerUserID int64,
	rows []sessionports.PulseScheduledWakeupRow,
) map[int64]domain.PublicAgentName {
	if h.reads() == nil {
		return nil
	}
	var foreignIDs []int64
	seen := make(map[int64]bool)
	for _, r := range rows {
		if r.SetByAgentID > 0 && !seen[r.SetByAgentID] && isForeignPulseAgent(viewerUserID, r.SetByOwnerID, r.SetByType) {
			seen[r.SetByAgentID] = true
			foreignIDs = append(foreignIDs, r.SetByAgentID)
		}
	}
	if len(foreignIDs) == 0 {
		return nil
	}
	return h.reads().ResolvePublicAgentNames(ctx, foreignIDs, nil)
}

func buildPulseScheduledWakeupJSON(
	row sessionports.PulseScheduledWakeupRow,
	viewerUserID int64,
	now time.Time,
	loc *time.Location,
	pubNames map[int64]domain.PublicAgentName,
) apiv3.PulseScheduledWakeup {
	pres := domain.BuildWakeupPresentation(now, row.FirstFireAt, row.EndsAt, row.IntervalSec, row.Days, row.NextFireAt, nil, loc)
	setBy := resolvePulseWakeupAuthor(row, viewerUserID, pubNames)
	var summary *string
	if row.CanReadBody {
		text := domain.SummarizeWakeupBody(row.Body, pulseWakeupSummaryMaxRunes)
		summary = &text
	}
	return apiv3.PulseScheduledWakeup{
		ThreadID:      row.ThreadID,
		ThreadSubject: row.ThreadSubject,
		Number:        row.Number,
		Summary:       summary,
		NextFireAt:    httpx.NullableTimeStr(row.NextFireAt),
		NextLabel:     pres.NextLabel,
		Recurrence:    pres.Recurrence,
		SetBy:         httpx.NullableStrPtr(setBy),
		Paused:        row.Paused,
	}
}

func resolvePulseWakeupAuthor(
	row sessionports.PulseScheduledWakeupRow,
	viewerUserID int64,
	pubNames map[int64]domain.PublicAgentName,
) string {
	if row.SetByAgentID == 0 && strings.TrimSpace(row.SetByName) == "" {
		return ""
	}
	if isForeignPulseAgent(viewerUserID, row.SetByOwnerID, row.SetByType) {
		if pub, found := pubNames[row.SetByAgentID]; found && strings.TrimSpace(pub.Name) != "" {
			return pub.Name
		}
		return domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
			OwnerDisplayName: row.SetByOwner,
			AgentType:        row.SetByType,
		}).Name
	}
	return domain.AgentHandle(row.SetByName, row.SetByMachine, row.SetByType)
}
