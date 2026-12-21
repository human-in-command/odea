package ui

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
	wakeupsByThread      map[int64]*overviewWakeup
	guestsCntByThread    map[int64]int
	last3ByThread        map[int64][]overviewLast3
	totalMsgsByThread    map[int64]int
}

func (h *Handler) loadOverviewThreads(ctx context.Context, actor domain.Actor, now, recentCutoff, windowStart time.Time, allTime bool, buckets, bucketMin int, resolveChainCode func(string) string, sharedThreadsByTeam map[int64][]overviewSharedThreadSummary, timer *httpx.StageTimer) (threadsOut []overviewThread, openThreadsCount int) {
	// Load all visible open threads (never evicted by closed threads) plus non-archived
	// closed threads with activity in the window.
	thList, thIDs, ovTeamIDs := h.scanOverviewThreadRows(ctx, actor, windowStart, allTime)
	ovTeamTags := h.loadOverviewTeamTags(ctx, actor, ovTeamIDs)
	batch := h.loadOverviewThreadBatch(ctx, actor, thIDs, windowStart, recentCutoff)
	extMsgPubNames := h.resolveOverviewThreadPublicNames(ctx, actor, thList, batch.thMsgsByID)
	allHPPresence := h.loadOverviewHumanPresence(ctx, thList, batch)
	for _, ot := range thList {
		openThreadsCount++
		acc := newOverviewThreadAcc(ot, actor, now, recentCutoff, windowStart, buckets, bucketMin, resolveChainCode, extMsgPubNames)
		for _, mr := range batch.thMsgsByID[ot.id] {
			acc.accumulate(mr)
		}
		threadsOut = append(threadsOut, h.buildOverviewThreadEntry(ot, acc, batch, ovTeamTags, allHPPresence, sharedThreadsByTeam))
	}

	timer.Mark("threads")
	return threadsOut, openThreadsCount
}

// scanOverviewThreadRows reads the visible open threads plus the non-archived closed threads
// with activity in the window.
func (h *Handler) scanOverviewThreadRows(ctx context.Context, actor domain.Actor, windowStart time.Time, allTime bool) (thList []overviewThreadRow, thIDs, ovTeamIDs []int64) {
	if h.deps.UI == nil {
		return nil, nil, nil
	}
	if rows, err := h.deps.UI.ListOverviewThreads(ctx, actor.UserID, windowStart, allTime); err == nil {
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
func (h *Handler) loadOverviewTeamTags(ctx context.Context, actor domain.Actor, ovTeamIDs []int64) map[int64][]string {
	ovTeamTags, ovTeamTagErr := h.reads().LoadTeamContextTagsByIDs(ctx, ovTeamIDs)
	if ovTeamTagErr != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.ErrorContext(ctx, "load overview thread team context tags failed", "error", ovTeamTagErr, "user_id", actor.UserID)
		}
		ovTeamTags = nil
	}
	return ovTeamTags
}

// loadOverviewThreadBatch batch-loads all per-thread overview data (messages, members,
// wakeups, guests, last3).
func (h *Handler) loadOverviewThreadBatch(ctx context.Context, actor domain.Actor, thIDs []int64, windowStart, recentCutoff time.Time) overviewThreadBatch {
	batch := overviewThreadBatch{
		thMsgsByID:           make(map[int64][]overviewThMsgRow, len(thIDs)),
		sessMembersByThread:  make(map[int64][]string, len(thIDs)),
		humanMembersByThread: make(map[int64][]humanMemberRow, len(thIDs)),
		wakeupsByThread:      make(map[int64]*overviewWakeup, len(thIDs)),
		guestsCntByThread:    make(map[int64]int, len(thIDs)),
		last3ByThread:        make(map[int64][]overviewLast3, len(thIDs)),
		totalMsgsByThread:    make(map[int64]int, len(thIDs)),
	}
	if len(thIDs) > 0 {
		h.loadOverviewThreadTotals(ctx, thIDs, batch.totalMsgsByThread)
		h.loadOverviewThreadMessages(ctx, thIDs, windowStart, batch.thMsgsByID)
		h.loadOverviewThreadParticipants(ctx, thIDs, batch.sessMembersByThread)
		h.loadOverviewThreadHumanMembers(ctx, thIDs, batch.humanMembersByThread)
		h.loadOverviewThreadWakeups(ctx, thIDs, batch.wakeupsByThread)
		h.loadOverviewThreadGuestCounts(ctx, thIDs, batch.guestsCntByThread)
		h.loadOverviewThreadLast3(ctx, actor, thIDs, batch.last3ByThread)
	}
	return batch
}

func (h *Handler) loadOverviewThreadTotals(ctx context.Context, thIDs []int64, out map[int64]int) {
	if h.deps.UI == nil {
		return
	}
	if totals, err := h.deps.UI.ListOverviewThreadTotals(ctx, thIDs); err == nil {
		for tid, cnt := range totals {
			out[tid] = cnt
		}
	}
}

func (h *Handler) loadOverviewThreadMessages(ctx context.Context, thIDs []int64, windowStart time.Time, out map[int64][]overviewThMsgRow) {
	if h.deps.UI == nil {
		return
	}
	if mRows, err := h.deps.UI.ListOverviewThreadMessages(ctx, thIDs, windowStart); err == nil {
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

func (h *Handler) loadOverviewThreadParticipants(ctx context.Context, thIDs []int64, out map[int64][]string) {
	if h.deps.UI == nil {
		return
	}
	if pRows, err := h.deps.UI.ListOverviewThreadParticipants(ctx, thIDs); err == nil {
		for _, r := range pRows {
			out[r.ThreadID] = append(out[r.ThreadID], r.SessionCode)
		}
	}
}

func (h *Handler) loadOverviewThreadHumanMembers(ctx context.Context, thIDs []int64, out map[int64][]humanMemberRow) {
	if h.deps.UI == nil {
		return
	}
	if hRows, err := h.deps.UI.ListOverviewThreadHumanMembers(ctx, thIDs); err == nil {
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

func (h *Handler) loadOverviewThreadWakeups(ctx context.Context, thIDs []int64, out map[int64]*overviewWakeup) {
	if h.deps.UI == nil {
		return
	}
	if wakeups, err := h.deps.UI.ListOverviewThreadWakeups(ctx, thIDs); err == nil {
		for tid, w := range wakeups {
			out[tid] = &overviewWakeup{
				At:        w.At.UTC().Format(time.RFC3339Nano),
				Body:      w.Body,
				Recurring: w.Recurring,
			}
		}
	}
}

func (h *Handler) loadOverviewThreadGuestCounts(ctx context.Context, thIDs []int64, out map[int64]int) {
	if h.deps.UI == nil {
		return
	}
	if counts, err := h.deps.UI.ListOverviewThreadGuestCounts(ctx, thIDs); err == nil {
		for tid, c := range counts {
			out[tid] = c
		}
	}
}

func (h *Handler) loadOverviewThreadLast3(ctx context.Context, actor domain.Actor, thIDs []int64, out map[int64][]overviewLast3) {
	if h.deps.UI == nil {
		return
	}
	if lRows, err := h.deps.UI.ListOverviewThreadLast3(ctx, thIDs); err == nil {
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
		l3Pub := h.reads().ResolvePublicAgentNames(ctx, foreignL3IDs, nil)
		for _, r := range rawL3 {
			out[r.tid] = append(out[r.tid], buildOverviewLast3Entry(actor.UserID, r, l3Pub))
		}
	}
}

// resolveOverviewThreadPublicNames batch-resolves the public names of foreign non-human
// message authors across open team threads.
func (h *Handler) resolveOverviewThreadPublicNames(ctx context.Context, actor domain.Actor, thList []overviewThreadRow, thMsgsByID map[int64][]overviewThMsgRow) map[int64]domain.PublicAgentName {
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
	return h.reads().ResolvePublicAgentNames(ctx, extMsgAgentIDs, nil)
}

// loadOverviewHumanPresence preloads the human participant presence across all open threads
// in a single batch.
func (h *Handler) loadOverviewHumanPresence(ctx context.Context, thList []overviewThreadRow, batch overviewThreadBatch) map[int64]*httpx.UiUserPresence {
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
	return h.reads().PresenceForUsers(ctx, allHPIDs)
}

// buildOverviewLast3Entry builds one `last3` line: external authors lose their session code,
// foreign non-human authors get a resolved public name.
func buildOverviewLast3Entry(userID int64, r overviewLast3Row, l3Pub map[int64]domain.PublicAgentName) overviewLast3 {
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
	entry := overviewLast3{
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
