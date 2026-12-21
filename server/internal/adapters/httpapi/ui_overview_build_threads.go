package httpapi

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// overviewThreadBatch holds the batch-loaded per-thread data (messages, members, wakeups,
// guests, last3) to avoid N+1 scans.
type overviewThreadBatch struct {
	thMsgsByID           map[int64][]overviewThMsgRow
	sessMembersByThread  map[int64][]string
	humanMembersByThread map[int64][]humanMemberRow
	wakeupsByThread      map[int64]*uiOverviewWakeup
	guestsCntByThread    map[int64]int
	last3ByThread        map[int64][]uiOverviewLast3
	totalMsgsByThread    map[int64]int
}

func (rt *Router) loadOverviewThreads(ctx context.Context, actor domain.Actor, now, recentCutoff, windowStart time.Time, allTime bool, buckets, bucketMin int, resolveChainCode func(string) string, sharedThreadsByTeam map[int64][]overviewSharedThreadSummary, timer *httpx.StageTimer) (threadsOut []uiOverviewThread, openThreadsCount int) {
	// Load all visible open threads (never evicted by closed threads) plus non-archived
	// closed threads with activity in the window.
	thList, thIDs, ovTeamIDs := rt.scanOverviewThreadRows(ctx, actor, windowStart, allTime)
	ovTeamTags := rt.loadOverviewTeamTags(ctx, actor, ovTeamIDs)
	batch := rt.loadOverviewThreadBatch(ctx, actor, thIDs, windowStart, recentCutoff)
	extMsgPubNames := rt.resolveOverviewThreadPublicNames(ctx, actor, thList, batch.thMsgsByID)
	allHPPresence := rt.loadOverviewHumanPresence(ctx, thList, batch)
	for _, ot := range thList {
		openThreadsCount++
		acc := newOverviewThreadAcc(ot, actor, now, recentCutoff, windowStart, buckets, bucketMin, resolveChainCode, extMsgPubNames)
		for _, mr := range batch.thMsgsByID[ot.id] {
			acc.accumulate(mr)
		}
		threadsOut = append(threadsOut, rt.buildOverviewThreadEntry(ot, acc, batch, ovTeamTags, allHPPresence, sharedThreadsByTeam))
	}

	timer.Mark("threads")
	return threadsOut, openThreadsCount
}

// scanOverviewThreadRows reads the visible open threads plus the non-archived closed threads
// with activity in the window.
func (rt *Router) scanOverviewThreadRows(ctx context.Context, actor domain.Actor, windowStart time.Time, allTime bool) (thList []overviewThreadRow, thIDs, ovTeamIDs []int64) {
	if rt.deps.UI == nil {
		return nil, nil, nil
	}
	if rows, err := rt.deps.UI.ListOverviewThreads(ctx, actor.UserID, windowStart, allTime); err == nil {
		for _, r := range rows {
			ot := overviewThreadRow{
				id:             r.ID,
				subj:           r.Subject,
				state:          string(r.State),
				thType:         r.Type,
				lastAct:        r.LastActivityAt,
				scope:          r.Scope,
				teamID:         r.TeamID,
				teamVisibility: r.TeamVisibility,
				teamName:       r.TeamName,
				orgName:        r.OrgName,
			}
			thList = append(thList, ot)
			thIDs = append(thIDs, ot.id)
			if ot.teamID != nil && *ot.teamID > 0 {
				ovTeamIDs = append(ovTeamIDs, *ot.teamID)
			}
		}
	}
	return thList, thIDs, ovTeamIDs
}

// loadOverviewTeamTags loads the context tags of the threads' teams; a failed read leaves them
// nil, exactly as before.
func (rt *Router) loadOverviewTeamTags(ctx context.Context, actor domain.Actor, ovTeamIDs []int64) map[int64][]string {
	ovTeamTags, ovTeamTagErr := rt.reads().LoadTeamContextTagsByIDs(ctx, ovTeamIDs)
	if ovTeamTagErr != nil {
		if rt.deps.Logger != nil {
			rt.deps.Logger.ErrorContext(ctx, "load overview thread team context tags failed", "error", ovTeamTagErr, "user_id", actor.UserID)
		}
		ovTeamTags = nil
	}
	return ovTeamTags
}

// loadOverviewThreadBatch batch-loads all per-thread overview data (messages, members,
// wakeups, guests, last3).
func (rt *Router) loadOverviewThreadBatch(ctx context.Context, actor domain.Actor, thIDs []int64, windowStart, recentCutoff time.Time) overviewThreadBatch {
	batch := overviewThreadBatch{
		thMsgsByID:           make(map[int64][]overviewThMsgRow, len(thIDs)),
		sessMembersByThread:  make(map[int64][]string, len(thIDs)),
		humanMembersByThread: make(map[int64][]humanMemberRow, len(thIDs)),
		wakeupsByThread:      make(map[int64]*uiOverviewWakeup, len(thIDs)),
		guestsCntByThread:    make(map[int64]int, len(thIDs)),
		last3ByThread:        make(map[int64][]uiOverviewLast3, len(thIDs)),
		totalMsgsByThread:    make(map[int64]int, len(thIDs)),
	}
	if len(thIDs) > 0 {
		rt.loadOverviewThreadTotals(ctx, thIDs, batch.totalMsgsByThread)
		rt.loadOverviewThreadMessages(ctx, thIDs, windowStart, batch.thMsgsByID)
		rt.loadOverviewThreadParticipants(ctx, thIDs, batch.sessMembersByThread)
		rt.loadOverviewThreadHumanMembers(ctx, thIDs, batch.humanMembersByThread)
		rt.loadOverviewThreadWakeups(ctx, thIDs, batch.wakeupsByThread)
		rt.loadOverviewThreadGuestCounts(ctx, thIDs, batch.guestsCntByThread)
		rt.loadOverviewThreadLast3(ctx, actor, thIDs, batch.last3ByThread)
	}
	return batch
}

func (rt *Router) loadOverviewThreadTotals(ctx context.Context, thIDs []int64, out map[int64]int) {
	if rt.deps.UI == nil {
		return
	}
	if totals, err := rt.deps.UI.ListOverviewThreadTotals(ctx, thIDs); err == nil {
		for tid, cnt := range totals {
			out[tid] = cnt
		}
	}
}

func (rt *Router) loadOverviewThreadMessages(ctx context.Context, thIDs []int64, windowStart time.Time, out map[int64][]overviewThMsgRow) {
	if rt.deps.UI == nil {
		return
	}
	if mRows, err := rt.deps.UI.ListOverviewThreadMessages(ctx, thIDs, windowStart); err == nil {
		for _, r := range mRows {
			out[r.ThreadID] = append(out[r.ThreadID], overviewThMsgRow{
				ts:               r.CreatedAt,
				sCode:            r.SessionCode,
				aID:              r.AuthorAgentID,
				aType:            r.AgentType,
				aName:            r.AgentName,
				mName:            r.MachineName,
				ownerUserID:      r.OwnerUserID,
				ownerDisplayName: r.OwnerDisplayName,
			})
		}
	}
}

func (rt *Router) loadOverviewThreadParticipants(ctx context.Context, thIDs []int64, out map[int64][]string) {
	if rt.deps.UI == nil {
		return
	}
	if pRows, err := rt.deps.UI.ListOverviewThreadParticipants(ctx, thIDs); err == nil {
		for _, r := range pRows {
			out[r.ThreadID] = append(out[r.ThreadID], r.SessionCode)
		}
	}
}

func (rt *Router) loadOverviewThreadHumanMembers(ctx context.Context, thIDs []int64, out map[int64][]humanMemberRow) {
	if rt.deps.UI == nil {
		return
	}
	if hRows, err := rt.deps.UI.ListOverviewThreadHumanMembers(ctx, thIDs); err == nil {
		for _, r := range hRows {
			out[r.ThreadID] = append(out[r.ThreadID], humanMemberRow{
				agentID:     r.AgentID,
				handle:      r.Handle,
				userID:      r.UserID,
				displayName: r.DisplayName,
			})
		}
	}
}

func (rt *Router) loadOverviewThreadWakeups(ctx context.Context, thIDs []int64, out map[int64]*uiOverviewWakeup) {
	if rt.deps.UI == nil {
		return
	}
	if wakeups, err := rt.deps.UI.ListOverviewThreadWakeups(ctx, thIDs); err == nil {
		for tid, w := range wakeups {
			out[tid] = &uiOverviewWakeup{
				At:        w.At.UTC().Format(time.RFC3339Nano),
				Body:      w.Body,
				Recurring: w.Recurring,
			}
		}
	}
}

func (rt *Router) loadOverviewThreadGuestCounts(ctx context.Context, thIDs []int64, out map[int64]int) {
	if rt.deps.UI == nil {
		return
	}
	if counts, err := rt.deps.UI.ListOverviewThreadGuestCounts(ctx, thIDs); err == nil {
		for tid, c := range counts {
			out[tid] = c
		}
	}
}

func (rt *Router) loadOverviewThreadLast3(ctx context.Context, actor domain.Actor, thIDs []int64, out map[int64][]uiOverviewLast3) {
	if rt.deps.UI == nil {
		return
	}
	if lRows, err := rt.deps.UI.ListOverviewThreadLast3(ctx, thIDs); err == nil {
		rawL3 := make([]overviewLast3Row, 0, len(lRows))
		var foreignL3IDs []int64
		for _, lr := range lRows {
			r := overviewLast3Row{
				tid:         lr.ThreadID,
				mid:         lr.MessageID,
				agentID:     lr.AgentID,
				authorOwner: lr.AuthorOwner,
				aCode:       lr.AuthorCode,
				aName:       lr.AuthorName,
				aType:       lr.AgentType,
				summary:     lr.Summary,
				excerpt:     lr.Excerpt,
				ts:          lr.CreatedAt,
			}
			if r.agentID > 0 && httpx.IsForeignOwner(actor.UserID, r.authorOwner) && !httpx.IsHumanAgentType(r.aType) && !domain.IsGuestAgentType(r.aType) {
				foreignL3IDs = append(foreignL3IDs, r.agentID)
			}
			rawL3 = append(rawL3, r)
		}
		l3Pub := rt.reads().ResolvePublicAgentNames(ctx, foreignL3IDs, nil)
		for _, r := range rawL3 {
			out[r.tid] = append(out[r.tid], buildOverviewLast3Entry(actor.UserID, r, l3Pub))
		}
	}
}

// resolveOverviewThreadPublicNames batch-resolves the public names of foreign non-human
// message authors across open team threads.
func (rt *Router) resolveOverviewThreadPublicNames(ctx context.Context, actor domain.Actor, thList []overviewThreadRow, thMsgsByID map[int64][]overviewThMsgRow) map[int64]domain.PublicAgentName {
	var extMsgAgentIDs []int64
	for _, ot := range thList {
		if ot.scope != "team" || ot.teamID == nil {
			continue
		}
		for _, mr := range thMsgsByID[ot.id] {
			if mr.aID != nil && *mr.aID > 0 && httpx.IsForeignOwner(actor.UserID, mr.ownerUserID) && !httpx.IsHumanAgentType(mr.aType) && !domain.IsGuestAgentType(mr.aType) {
				extMsgAgentIDs = append(extMsgAgentIDs, *mr.aID)
			}
		}
	}
	return rt.reads().ResolvePublicAgentNames(ctx, extMsgAgentIDs, nil)
}

// loadOverviewHumanPresence preloads the human participant presence across all open threads
// in a single batch.
func (rt *Router) loadOverviewHumanPresence(ctx context.Context, thList []overviewThreadRow, batch overviewThreadBatch) map[int64]*httpx.UiUserPresence {
	var allHPIDs []int64
	allHPSeen := make(map[int64]struct{})
	add := func(uid int64) {
		if uid > 0 {
			if _, dup := allHPSeen[uid]; !dup {
				allHPSeen[uid] = struct{}{}
				allHPIDs = append(allHPIDs, uid)
			}
		}
	}
	for _, ot := range thList {
		for _, hm := range batch.humanMembersByThread[ot.id] {
			add(hm.userID)
		}
		for _, mr := range batch.thMsgsByID[ot.id] {
			if mr.aID != nil && httpx.IsHumanAgentType(mr.aType) {
				add(mr.ownerUserID)
			}
		}
	}
	return rt.reads().PresenceForUsers(ctx, allHPIDs)
}

// buildOverviewLast3Entry builds one `last3` line: external authors lose their session code,
// foreign non-human authors get a resolved public name.
func buildOverviewLast3Entry(userID int64, r overviewLast3Row, l3Pub map[int64]domain.PublicAgentName) uiOverviewLast3 {
	isForeign := httpx.IsForeignOwner(userID, r.authorOwner)
	isExternal := isForeign || domain.IsGuestAgentType(r.aType)
	codeVal := r.aCode
	authorName := r.aName
	var pubSrc *string
	if isExternal {
		codeVal = nil
	}
	if isForeign && r.agentID > 0 && !httpx.IsHumanAgentType(r.aType) && !domain.IsGuestAgentType(r.aType) {
		if pn, ok := l3Pub[r.agentID]; ok {
			authorName = pn.Name
			pubSrc = &pn.Source
		} else {
			pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{AgentType: r.aType})
			authorName = pn.Name
			pubSrc = &pn.Source
		}
	}
	entry := uiOverviewLast3{
		ID:         r.mid,
		AuthorCode: codeVal,
		AuthorName: authorName,
		CreatedAt:  r.ts.UTC().Format(time.RFC3339Nano),
	}
	if isExternal {
		entry.External = true
	}
	entry.PublicNameSource = pubSrc
	if r.summary != "" {
		entry.Summary = &r.summary
	} else {
		entry.Excerpt = &r.excerpt
	}
	return entry
}
