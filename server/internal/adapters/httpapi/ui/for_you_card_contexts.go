package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) applyForYouCardContexts(ctx context.Context, userID int64, sections *forYouSections) {
	slots := forYouItemSlots(sections)
	itemSessionIDs, actionIDs, ownThreadIDs := forYouItemRefIDs(slots)
	itemThreads, itemThreadsErr := h.loadForYouItemThreads(ctx, userID, actionIDs, itemSessionIDs)
	itemThreadIDs := ownThreadIDs
	for id := range itemThreads.ThreadSubjects {
		itemThreadIDs = append(itemThreadIDs, id)
	}

	spacedThreadIDs := forYouSpacedThreadIDs(sections)
	contexts := h.loadForYouThreadContexts(ctx, userID, unionIDs(spacedThreadIDs, itemThreadIDs))
	h.applyForYouThreadSpaces(ctx, userID, sections, spacedThreadIDs, contexts)

	spacedSessionIDs := forYouSpacedSessionIDs(sections)
	sessions := h.loadForYouSessionProjects(ctx, userID, unionIDs(spacedSessionIDs, itemSessionIDs))
	h.applyForYouSessionSpaces(ctx, userID, sections, spacedSessionIDs, sessions)

	if len(slots) == 0 {
		return
	}
	sections.unread.Read(ctx, apiv3.UnreadPartSessionProjects, itemThreadsErr)
	threadProjects := make(map[int64]string)
	for _, id := range itemThreadIDs {
		if projects := contexts[id].Projects; len(projects) > 0 {
			threadProjects[id] = projects[0]
		}
	}
	repoSlots, repoColors, err := h.loadRepoColorSlots(ctx, userID)
	sections.unread.Read(ctx, apiv3.UnreadPartRepoColors, err)
	lookup := forYouItemLookup{
		SessionProjects: sessions.projectsOf(userID, itemSessionIDs),
		Threads:         itemThreads,
		ThreadProjects:  threadProjects,
		RepoSlots:       repoSlots,
		RepoColors:      repoColors,
	}
	for _, sl := range slots {
		*sl.ctx = resolveForYouItemContext(sl.refs, lookup)
	}
}

func (h *Handler) loadForYouThreadContexts(ctx context.Context, userID int64, threadIDs []int64) map[int64]httpx.ThreadContext {
	reads := h.reads()
	if reads == nil || len(threadIDs) == 0 {
		return map[int64]httpx.ThreadContext{}
	}
	return reads.LoadThreadContexts(ctx, userID, threadIDs)
}

// forYouSessionProjects is the one read behind both the spaces and the project of the
// sessions named by cards.
type forYouSessionProjects struct {
	index    *domain.ProjectIndex
	rows     []httpx.SessionProjectRow
	indexErr error
	rowsErr  error
}

func (h *Handler) loadForYouSessionProjects(ctx context.Context, userID int64, sessionIDs []int64) forYouSessionProjects {
	var out forYouSessionProjects
	if h.deps.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return out
	}
	out.index, out.indexErr = h.LoadProjectIndex(ctx, userID)
	if out.indexErr != nil {
		return out
	}
	rows, err := h.deps.UI.ListSessionProjectRows(ctx, sessionIDs)
	out.rows, out.rowsErr = ToHTTPXSessionProjectRows(rows), err
	return out
}

func (p forYouSessionProjects) rowsOf(sessionIDs []int64) []httpx.SessionProjectRow {
	wanted := make(map[int64]struct{}, len(sessionIDs))
	for _, id := range sessionIDs {
		wanted[id] = struct{}{}
	}
	out := make([]httpx.SessionProjectRow, 0, len(sessionIDs))
	for _, row := range p.rows {
		if _, ok := wanted[row.SessionID]; ok {
			out = append(out, row)
		}
	}
	return out
}

func (p forYouSessionProjects) projectsOf(userID int64, sessionIDs []int64) map[int64]domain.ProjectIndexRepo {
	out := make(map[int64]domain.ProjectIndexRepo, len(sessionIDs))
	if p.index == nil || p.indexErr != nil || p.rowsErr != nil {
		return out
	}
	for _, row := range p.rowsOf(sessionIDs) {
		if project, ok := httpx.ResolveSessionProject(userID, p.index, row.Input, row.MachineOwner); ok {
			out[row.SessionID] = project
		}
	}
	return out
}

func forYouSpacedThreadIDs(sections *forYouSections) []int64 {
	ids := make(map[int64]struct{})
	add := func(id int64) {
		if id > 0 {
			ids[id] = struct{}{}
		}
	}
	for _, t := range sections.threads {
		add(t.ThreadID)
	}
	for _, q := range sections.questions {
		add(q.ThreadID)
	}
	for _, i := range sections.pendingInvites {
		add(i.ThreadOrZero())
	}
	for _, p := range sections.gatewayProposals {
		add(p.ThreadOrZero())
	}
	for _, i := range sections.documents {
		add(i.ThreadID)
	}
	for _, i := range sections.decks {
		add(i.ThreadID)
	}
	for _, jr := range sections.joinRequests {
		add(jr.ThreadOrZero())
	}
	for _, lr := range sections.launchRefusals {
		if lr.sessionID == 0 {
			add(lr.threadID)
		}
	}
	return mapKeysInt64(ids)
}

func (h *Handler) applyForYouThreadSpaces(ctx context.Context, userID int64, sections *forYouSections, spacedThreadIDs []int64, contexts map[int64]httpx.ThreadContext) {
	for _, id := range spacedThreadIDs {
		sections.unread.Add(contexts[id].Unread...)
	}
	for i := range sections.threads {
		sections.threads[i].SetContext(contexts[sections.threads[i].ThreadID])
	}
	httpx.ApplyThreadSpaces(sections.questions, contexts)
	httpx.ApplyThreadSpaces(sections.pendingInvites, contexts)
	httpx.ApplyThreadSpaces(sections.gatewayProposals, contexts)
	httpx.ApplyThreadSpaces(sections.documents, contexts)
	httpx.ApplyThreadSpaces(sections.decks, contexts)
	httpx.ApplyThreadSpaces(sections.joinRequests, contexts)
	for i := range sections.launchRefusals {
		if sections.launchRefusals[i].sessionID == 0 && sections.launchRefusals[i].threadID > 0 {
			sections.launchRefusals[i].SetSpaces(contexts[sections.launchRefusals[i].threadID].Spaces)
		}
	}
	if len(sections.decks) > 0 || len(sections.documents) > 0 {
		repoSlots, repoColors, err := h.loadRepoColorSlots(ctx, userID)
		sections.unread.Read(ctx, apiv3.UnreadPartRepoColors, err)
		applyDeckThreadProjectsAndColors(sections.decks, contexts, repoSlots, repoColors)
		applyDeckThreadProjectsAndColors(sections.documents, contexts, repoSlots, repoColors)
	}
}

func forYouSpacedSessionIDs(sections *forYouSections) []int64 {
	ids := make(map[int64]struct{})
	add := func(id int64) {
		if id > 0 {
			ids[id] = struct{}{}
		}
	}
	for _, c := range sections.handoffs {
		add(c.SessionID)
	}
	for _, c := range sections.contextSessions {
		add(c.SessionID)
	}
	for _, c := range sections.compactions {
		add(c.session)
	}
	for _, p := range sections.permissions {
		add(p.SpacedSessionID())
	}
	for _, lr := range sections.launchRefusals {
		add(lr.sessionID)
	}
	return mapKeysInt64(ids)
}

func (h *Handler) applyForYouSessionSpaces(ctx context.Context, userID int64, sections *forYouSections, sessionIDs []int64, read forYouSessionProjects) {
	spaces := map[int64]domain.SpaceSet{}
	if len(sessionIDs) > 0 && h.deps.UI != nil && userID > 0 {
		indexRead := sections.unread.Read(ctx, apiv3.UnreadPartProjectIndex, read.indexErr)
		if indexRead && sections.unread.Read(ctx, apiv3.UnreadPartSessionProjects, read.rowsErr) {
			spaces = httpx.ResolveSessionSpacesFromRows(userID, read.index, read.rowsOf(sessionIDs))
		} else {
			spaces = httpx.UnreadableSpaces(sessionIDs)
		}
	}
	httpx.ApplySessionSpaces(sections.handoffs, spaces)
	httpx.ApplySessionSpaces(sections.contextSessions, spaces)
	httpx.ApplySessionSpaces(sections.compactions, spaces)
	for i := range sections.permissions {
		sections.permissions[i].SetSpaces(spaces[sections.permissions[i].SpacedSessionID()])
	}
	for i := range sections.launchRefusals {
		if sections.launchRefusals[i].sessionID > 0 {
			sections.launchRefusals[i].SetSpaces(spaces[sections.launchRefusals[i].sessionID])
		}
	}
}

func unionIDs(first, second []int64) []int64 {
	seen := make(map[int64]struct{}, len(first)+len(second))
	for _, ids := range [][]int64{first, second} {
		for _, id := range ids {
			seen[id] = struct{}{}
		}
	}
	return mapKeysInt64(seen)
}
