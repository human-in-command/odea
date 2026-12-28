package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type forYouItemRefs struct {
	SessionID     int64
	ActionID      int64
	ThreadID      int64 // the thread the card names itself, already readable; 0 when none
	ThreadSubject string
	RepoName      string
}

type forYouItemThreads struct {
	ActionThreads  map[int64]int64
	SessionThreads map[int64]int64
	ThreadSubjects map[int64]string
}

type forYouItemLookup struct {
	SessionProjects map[int64]domain.ProjectIndexRepo
	Threads         forYouItemThreads
	ThreadProjects  map[int64]string
	RepoSlots       map[string]int
	RepoColors      map[string]string
}

func resolveForYouItemContext(refs forYouItemRefs, itemLookup forYouItemLookup) httpx.ForYouItemContext {
	var out httpx.ForYouItemContext
	thread, subject := refs.ThreadID, refs.ThreadSubject
	if thread == 0 {
		origin, ok := itemLookup.Threads.ActionThreads[refs.ActionID]
		if !ok && refs.SessionID != 0 {
			origin, ok = itemLookup.Threads.SessionThreads[refs.SessionID]
		}
		if readable, can := itemLookup.Threads.ThreadSubjects[origin]; ok && can {
			thread, subject = origin, readable
		}
	}
	out.SetThread(thread, subject)

	name := ""
	if refs.SessionID != 0 {
		if p, ok := itemLookup.SessionProjects[refs.SessionID]; ok {
			name = p.DisplayName
		}
	}
	if name == "" && thread != 0 {
		name = itemLookup.ThreadProjects[thread]
	}
	if name == "" {
		name = refs.RepoName
	}
	if name == "" {
		out.SetProject("", nil, nil)
		return out
	}
	slot, hex := domain.ProjectColor(name, itemLookup.RepoSlots, itemLookup.RepoColors)
	var hexPtr *string
	if hex != "" {
		hexPtr = &hex
	}
	out.SetProject(name, &slot, hexPtr)
	return out
}

type forYouItemSlot struct {
	ctx  *httpx.ForYouItemContext
	refs forYouItemRefs
}

func (h *Handler) applyForYouItemContext(ctx context.Context, userID int64, sections *forYouSections) {
	slots := forYouItemSlots(sections)
	if len(slots) == 0 {
		return
	}
	sessionIDs := make(map[int64]struct{})
	actionIDs := make(map[int64]struct{})
	ownThreads := make(map[int64]struct{})
	for _, sl := range slots {
		if sl.refs.SessionID != 0 {
			sessionIDs[sl.refs.SessionID] = struct{}{}
		}
		if sl.refs.ActionID != 0 {
			actionIDs[sl.refs.ActionID] = struct{}{}
		}
		if sl.refs.ThreadID != 0 {
			ownThreads[sl.refs.ThreadID] = struct{}{}
		}
	}
	threads := h.loadForYouItemThreads(ctx, userID, mapKeysInt64(actionIDs), mapKeysInt64(sessionIDs), sections)

	threadIDs := mapKeysInt64(ownThreads)
	for id := range threads.ThreadSubjects {
		threadIDs = append(threadIDs, id)
	}
	threadProjects := make(map[int64]string)
	if reads := h.reads(); reads != nil && len(threadIDs) > 0 {
		for id, tc := range reads.LoadThreadContexts(ctx, userID, threadIDs) {
			if len(tc.Projects) > 0 {
				threadProjects[id] = tc.Projects[0]
			}
		}
	}
	repoSlots, repoColors, err := h.loadRepoColorSlots(ctx, userID)
	sections.unread.Read(ctx, apiv3.UnreadPartRepoColors, err)
	itemLookup := forYouItemLookup{
		SessionProjects: h.loadSessionProjects(ctx, userID, mapKeysInt64(sessionIDs)),
		Threads:         threads,
		ThreadProjects:  threadProjects,
		RepoSlots:       repoSlots,
		RepoColors:      repoColors,
	}
	for _, sl := range slots {
		*sl.ctx = resolveForYouItemContext(sl.refs, itemLookup)
	}
}

func (h *Handler) loadForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64, sections *forYouSections) forYouItemThreads {
	empty := forYouItemThreads{
		ActionThreads:  map[int64]int64{},
		SessionThreads: map[int64]int64{},
		ThreadSubjects: map[int64]string{},
	}
	if h.deps.UI == nil || userID <= 0 || (len(actionIDs) == 0 && len(sessionIDs) == 0) {
		return empty
	}
	actionThreads, sessionThreads, threadSubjects, err := h.deps.UI.ListForYouItemThreads(ctx, userID, actionIDs, sessionIDs)
	if !sections.unread.Read(ctx, apiv3.UnreadPartSessionProjects, err) {
		return empty
	}
	return forYouItemThreads{ActionThreads: actionThreads, SessionThreads: sessionThreads, ThreadSubjects: threadSubjects}
}

func (h *Handler) loadSessionProjects(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.ProjectIndexRepo {
	out := make(map[int64]domain.ProjectIndexRepo, len(sessionIDs))
	if h.deps.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return out
	}
	idx, err := h.LoadProjectIndex(ctx, userID)
	if err != nil || idx == nil {
		return out
	}
	rows, err := h.deps.UI.ListSessionProjectRows(ctx, sessionIDs)
	if err != nil {
		return out
	}
	for _, row := range ToHTTPXSessionProjectRows(rows) {
		if p, ok := httpx.ResolveSessionProject(userID, idx, row.Input, row.MachineOwner); ok {
			out[row.SessionID] = p
		}
	}
	return out
}

func forYouItemSlots(sections *forYouSections) []forYouItemSlot {
	var out []forYouItemSlot
	for i := range sections.handoffs {
		c := &sections.handoffs[i]
		out = append(out, forYouItemSlot{&c.ForYouItemContext, forYouItemRefs{SessionID: c.SessionID, ActionID: c.actionID}})
	}
	for i := range sections.compactions {
		c := &sections.compactions[i]
		out = append(out, forYouItemSlot{&c.ForYouItemContext, forYouItemRefs{SessionID: c.session, ActionID: c.ID}})
	}
	for _, p := range sections.permissions {
		if w := p.Wait(); w != nil {
			out = append(out, forYouItemSlot{&w.ForYouItemContext, forYouItemRefs{SessionID: w.SessionID, ActionID: w.ID.ActionID()}})
		} else if r := p.Request(); r != nil {
			out = append(out, forYouItemSlot{&r.ForYouItemContext, forYouItemRefs{SessionID: r.SessionID}})
		}
	}
	for i := range sections.joinRequests {
		j := &sections.joinRequests[i]
		out = append(out, forYouItemSlot{&j.ForYouItemContext, forYouItemRefs{
			ThreadID: j.ThreadOrZero(), ThreadSubject: derefItemString(j.ThreadSubject), RepoName: derefItemString(j.Repository),
		}})
	}
	for i := range sections.pendingInvites {
		inv := &sections.pendingInvites[i]
		out = append(out, forYouItemSlot{&inv.ForYouItemContext, forYouItemRefs{
			SessionID: derefItemInt64(inv.TargetSessionID), ThreadID: inv.ThreadOrZero(), ThreadSubject: derefItemString(inv.ThreadSubject),
		}})
	}
	for i := range sections.gatewayProposals {
		p := &sections.gatewayProposals[i]
		out = append(out, forYouItemSlot{&p.ForYouItemContext, forYouItemRefs{ThreadID: p.ThreadOrZero(), ThreadSubject: derefItemString(p.ThreadSubject)}})
	}
	for i := range sections.alerts {
		alert := &sections.alerts[i]
		name := alert.DisplayName
		if name == "" {
			name = alert.RepositoryName
		}
		out = append(out, forYouItemSlot{&alert.ForYouItemContext, forYouItemRefs{RepoName: name}})
	}
	return out
}

func mapKeysInt64(set map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}

func derefItemString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefItemInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
