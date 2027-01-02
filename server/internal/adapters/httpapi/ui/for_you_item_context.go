package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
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

func forYouItemRefIDs(slots []forYouItemSlot) (sessionIDs, actionIDs, ownThreadIDs []int64) {
	sessions := make(map[int64]struct{})
	actions := make(map[int64]struct{})
	threads := make(map[int64]struct{})
	for _, sl := range slots {
		if sl.refs.SessionID != 0 {
			sessions[sl.refs.SessionID] = struct{}{}
		}
		if sl.refs.ActionID != 0 {
			actions[sl.refs.ActionID] = struct{}{}
		}
		if sl.refs.ThreadID != 0 {
			threads[sl.refs.ThreadID] = struct{}{}
		}
	}
	return mapKeysInt64(sessions), mapKeysInt64(actions), mapKeysInt64(threads)
}

func (h *Handler) loadForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64) (forYouItemThreads, error) {
	empty := forYouItemThreads{
		ActionThreads:  map[int64]int64{},
		SessionThreads: map[int64]int64{},
		ThreadSubjects: map[int64]string{},
	}
	if h.deps.UI == nil || userID <= 0 || (len(actionIDs) == 0 && len(sessionIDs) == 0) {
		return empty, nil
	}
	actionThreads, sessionThreads, threadSubjects, err := h.deps.UI.ListForYouItemThreads(ctx, userID, actionIDs, sessionIDs)
	if err != nil {
		return empty, err
	}
	return forYouItemThreads{ActionThreads: actionThreads, SessionThreads: sessionThreads, ThreadSubjects: threadSubjects}, nil
}

func forYouItemSlots(sections *forYouSections) []forYouItemSlot {
	var out []forYouItemSlot
	for i := range sections.handoffs {
		c := &sections.handoffs[i]
		out = append(out, forYouItemSlot{&c.ForYouItemContext, forYouItemRefs{SessionID: c.SessionID, ActionID: c.actionID}})
	}
	for i := range sections.launchRefusals {
		c := &sections.launchRefusals[i]
		out = append(out, forYouItemSlot{&c.ForYouItemContext, forYouItemRefs{
			SessionID: c.sessionID, ActionID: c.actionID, ThreadID: c.threadID, ThreadSubject: c.threadSubject, RepoName: c.Repo,
		}})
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
