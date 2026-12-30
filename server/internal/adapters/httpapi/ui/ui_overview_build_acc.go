package ui

import (
	"context"
	uiapp "odea/server/internal/app/ui"
	"sort"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) loadOverviewHumans(ctx context.Context, actor domain.Actor, windowStart, recentCutoff time.Time, reqCache *overviewReadCache) (humansOut []overviewHuman) {
	// Load humans.
	if h.deps.UI != nil {
		rows, err := h.deps.UI.ListOverviewHumans(ctx, actor.UserID)
		reqCache.fail(err)
		if err == nil {
			hList := make([]overviewHumRow, 0, len(rows))
			hIDs := make([]int64, 0, len(rows))
			for _, row := range rows {
				hList = append(hList, overviewHumRow{
					aid:      row.AgentID,
					handle:   row.Handle,
					name:     row.Name,
					mach:     row.Machine,
					repo:     row.Repo,
					lastSeen: row.LastSeen,
				})
				hIDs = append(hIDs, row.AgentID)
			}

			humCountsByID := make(map[int64][]humanThreadCount, len(hIDs))
			if len(hIDs) > 0 {
				mRows, mErr := h.deps.UI.ListOverviewHumanThreadCounts(ctx, hIDs, windowStart, recentCutoff)
				reqCache.fail(mErr)
				for _, row := range mRows {
					humCountsByID[row.AgentID] = append(humCountsByID[row.AgentID], humanThreadCount{
						threadID: row.ThreadID,
						count:    row.Count,
						recent:   row.Recent,
					})
				}
			}
			// The threads each human still takes part in, to flag `member` on their lines.
			humanMembers := h.loadWriterMembers(ctx, hIDs, humCountsByID)

			for _, hr := range hList {
				hMsgs := 0
				hRecent := 0
				for _, hc := range humCountsByID[hr.aid] {
					hMsgs += hc.count
					hRecent += hc.recent
				}
				hThreads := humanThreadEntries(hr.aid, humCountsByID[hr.aid], humanMembers)
				humansOut = append(humansOut, overviewHuman{
					AgentID:    hr.aid,
					Handle:     hr.handle,
					Name:       hr.name,
					Machine:    hr.mach,
					Repo:       hr.repo,
					AgentType:  "human",
					LastSeenAt: hr.lastSeen.UTC().Format(time.RFC3339Nano),
					Messages:   hMsgs,
					Recent:     hRecent,
					Threads:    hThreads,
				})
			}
		}
	}

	return humansOut
}

func (h *Handler) loadOverviewGuestsSharing(ctx context.Context, actor domain.Actor, now, windowStart, recentCutoff time.Time, availData overviewSharingData, sharedThreadsByTeam map[int64][]overviewSharedThreadSummary, sessionsOut []OverviewSession, threadsOut []overviewThread, unread *uiapp.UnreadParts, reqCache *overviewReadCache) (guestsOut []overviewGuest, sharingSummary overviewSharing, orgsOut []overviewOrg, teamsOut []overviewTeam) {
	// Load active guests.
	if h.deps.UI != nil {
		rows, err := h.deps.UI.ListOverviewActiveGuests(ctx, actor.UserID)
		reqCache.fail(err)
		if err == nil {
			for _, row := range rows {
				guestsOut = append(guestsOut, overviewGuest{
					AgentID:     row.AgentID,
					Handle:      row.Handle,
					Name:        row.Name,
					Machine:     row.Machine,
					Repo:        "aucun",
					AgentType:   "guest",
					LastSeenAt:  row.AgentLastSeenAt.UTC().Format(time.RFC3339Nano),
					Messages:    0,
					Recent:      0,
					Threads:     []overviewGuestThread{},
					Guest:       true,
					DisplayName: row.DisplayName,
					ThreadID:    row.ThreadID,
					Active:      true,
					Presence:    httpx.BuildGatewayPresence(row.GatewayLastSeenAt, row.PreviousCallAt, row.ReadUpTo, now),
				})
			}
		}
	}

	h.addGuestVolumes(ctx, guestsOut, windowStart, recentCutoff)

	sharingSummary, orgsOut, teamsOut = h.loadOverviewSharingSummary(ctx, actor.UserID, availData, sharedThreadsByTeam, reqCache)
	h.addOverviewContexts(ctx, actor.UserID, sessionsOut, threadsOut, unread)
	return guestsOut, sharingSummary, orgsOut, teamsOut
}

// overviewThreadAcc accumulates one thread's window statistics while scanning its messages.
type overviewThreadAcc struct {
	thMsgs, thRecent int
	sessMap          map[string]int
	sessRecentMap    map[string]int
	sessSeries       map[string][]int
	sessOrder        []string
	humMap           map[int64]*overviewThreadHuman
	humOrder         []int64
	extAuthors       map[int64]*overviewExtAuthor
	thSeries         []int
	recentSeries     []int

	isTeamThread     bool
	teamID           *int64
	userID           int64
	now              time.Time
	recentCutoff     time.Time
	windowStart      time.Time
	buckets          int
	bucketMin        int
	resolveChainCode func(string) string
	extMsgPubNames   map[int64]domain.PublicAgentName
}

func newOverviewThreadAcc(ot overviewThreadRow, actor domain.Actor, now, recentCutoff, windowStart time.Time, buckets, bucketMin int, resolveChainCode func(string) string, extMsgPubNames map[int64]domain.PublicAgentName) *overviewThreadAcc {
	return &overviewThreadAcc{
		sessMap:          make(map[string]int),
		sessRecentMap:    make(map[string]int),
		sessSeries:       make(map[string][]int),
		sessOrder:        make([]string, 0),
		humMap:           make(map[int64]*overviewThreadHuman),
		humOrder:         make([]int64, 0),
		extAuthors:       make(map[int64]*overviewExtAuthor),
		thSeries:         make([]int, buckets),
		recentSeries:     make([]int, 24),
		isTeamThread:     ot.scope == "team" && ot.teamID != nil,
		teamID:           ot.teamID,
		userID:           actor.UserID,
		now:              now,
		recentCutoff:     recentCutoff,
		windowStart:      windowStart,
		buckets:          buckets,
		bucketMin:        bucketMin,
		resolveChainCode: resolveChainCode,
		extMsgPubNames:   extMsgPubNames,
	}
}

// accumulate folds one message into the thread's window statistics.
func (a *overviewThreadAcc) accumulate(mr overviewThMsgRow) {
	a.thMsgs++
	isRecent := !mr.ts.Before(a.recentCutoff)
	if isRecent {
		a.thRecent++
	}
	idx := int(mr.ts.Sub(a.windowStart).Minutes()) / a.bucketMin
	if idx < 0 {
		idx = 0
	}
	if idx >= a.buckets {
		idx = a.buckets - 1
	}
	a.thSeries[idx]++
	rIdx := 23 - int(a.now.Sub(mr.ts).Minutes())/5
	if rIdx >= 0 && rIdx < 24 {
		a.recentSeries[rIdx]++
	}
	if a.isTeamThread && mr.aID != nil && mr.ownerUserID != 0 && mr.ownerUserID != a.userID {
		a.accumulateExtAuthor(mr)
	}
	if mr.sCode != "" {
		a.accumulateSessionMessage(mr, isRecent, idx)
	} else if mr.aID != nil && httpx.IsHumanAgentType(mr.aType) {
		a.accumulateHumanMessage(mr, isRecent, idx)
	}
}

// accumulateExtAuthor counts a foreign author of a team thread.
func (a *overviewThreadAcc) accumulateExtAuthor(mr overviewThMsgRow) {
	ea, ok := a.extAuthors[*mr.aID]
	if !ok {
		isHum := httpx.IsHumanAgentType(mr.aType)
		extName := mr.aName
		pubSrc := ""
		if isHum {
			if mr.ownerDisplayName != "" {
				extName = mr.ownerDisplayName
			}
		} else if !domain.IsGuestAgentType(mr.aType) {
			if pn, ok := a.extMsgPubNames[*mr.aID]; ok {
				extName = pn.Name
				pubSrc = pn.Source
			} else {
				pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: mr.ownerDisplayName,
					AgentType:        mr.aType,
				})
				extName = pn.Name
				pubSrc = pn.Source
			}
		}
		ea = &overviewExtAuthor{
			name:             extName,
			owner:            mr.ownerDisplayName,
			agentType:        mr.aType,
			publicNameSource: pubSrc,
			human:            isHum,
		}
		a.extAuthors[*mr.aID] = ea
	}
	ea.messages++
}

// accumulateSessionMessage folds a session-authored message into the session lines.
func (a *overviewThreadAcc) accumulateSessionMessage(mr overviewThMsgRow, isRecent bool, idx int) {
	foldedCode := a.resolveChainCode(mr.sCode)
	if _, ok := a.sessMap[foldedCode]; !ok {
		a.sessOrder = append(a.sessOrder, foldedCode)
		a.sessSeries[foldedCode] = make([]int, a.buckets)
	}
	a.sessMap[foldedCode]++
	if isRecent {
		a.sessRecentMap[foldedCode]++
	}
	a.sessSeries[foldedCode][idx]++
}

// accumulateHumanMessage folds a human-authored message into the human lines.
func (a *overviewThreadAcc) accumulateHumanMessage(mr overviewThMsgRow, isRecent bool, idx int) {
	entry, ok := a.humMap[*mr.aID]
	if !ok {
		hSeries := make([]int, a.buckets)
		hName := mr.aName
		if mr.ownerDisplayName != "" {
			hName = mr.ownerDisplayName
		}
		entry = &overviewThreadHuman{
			AgentID:  *mr.aID,
			Handle:   domain.FormatHumanHandle(mr.aName),
			Name:     hName,
			Messages: 0,
			Recent:   0,
			Series:   hSeries,
		}
		a.humMap[*mr.aID] = entry
		a.humOrder = append(a.humOrder, *mr.aID)
	}
	entry.Messages++
	if isRecent {
		entry.Recent++
	}
	entry.Series[idx]++
}

// buildOverviewThreadEntry assembles one `window.threads` line from the accumulated stats
// and the batch data.
func (h *Handler) buildOverviewThreadEntry(ot overviewThreadRow, acc *overviewThreadAcc, batch overviewThreadBatch, ovTeamTags map[int64][]string, allHPPresence map[int64]*httpx.UiUserPresence, sharedThreadsByTeam map[int64][]overviewSharedThreadSummary) overviewThread {
	thSessions := threadSessionLines(acc, batch.sessMembersByThread[ot.id])
	thHumans := threadHumanEntries(acc.humOrder, acc.humMap, batch.humanMembersByThread[ot.id])
	members := threadMemberCodes(acc, batch.sessMembersByThread[ot.id])
	humanMembers := threadHumanMemberRefs(acc, batch.humanMembersByThread[ot.id])
	humanParticipants := threadHumanParticipants(ot, acc, batch, allHPPresence)
	sharingVal := threadSharingLine(ot, acc, ovTeamTags, sharedThreadsByTeam)
	externalOut := threadExternalLines(acc)
	last3 := batch.last3ByThread[ot.id]
	if last3 == nil {
		last3 = make([]overviewLast3, 0)
	}
	thMsgsTotal := batch.totalMsgsByThread[ot.id]
	if thMsgsTotal < acc.thMsgs {
		thMsgsTotal = acc.thMsgs
	}
	return overviewThread{
		ID:                ot.id,
		Subject:           ot.subj,
		State:             domain.ThreadState(ot.state),
		TeamID:            ot.teamID,
		Members:           members,
		HumanMembers:      humanMembers,
		HumanParticipants: humanParticipants,
		Type:              ot.thType,
		LastActivityAt:    ot.lastAct.UTC().Format(time.RFC3339Nano),
		Sharing:           sharingVal,
		External:          externalOut,
		Messages:          acc.thMsgs,
		MessagesTotal:     thMsgsTotal,
		Recent:            acc.thRecent,
		NextWakeup:        batch.wakeupsByThread[ot.id],
		Sessions:          thSessions,
		Humans:            thHumans,
		Guests:            batch.guestsCntByThread[ot.id],
		Series:            acc.thSeries,
		RecentSeries:      acc.recentSeries,
		Last3:             last3,
	}
}

// threadSessionLines builds `threads[].sessions`: the current live session participants
// (folded to handoff chain heads) flag the member lines.
func threadSessionLines(acc *overviewThreadAcc, participants []string) []overviewThreadSession {
	currentMembers := make(map[string]struct{}, len(participants))
	for _, sc := range participants {
		currentMembers[acc.resolveChainCode(sc)] = struct{}{}
	}
	thSessions := make([]overviewThreadSession, 0, len(acc.sessOrder))
	for _, sc := range acc.sessOrder {
		_, isMember := currentMembers[sc]
		thSessions = append(thSessions, overviewThreadSession{
			Code:     sc,
			Messages: acc.sessMap[sc],
			Recent:   acc.sessRecentMap[sc],
			Series:   acc.sessSeries[sc],
			Member:   isMember,
		})
	}
	return thSessions
}

// threadMemberCodes lists the passive member session codes (participating but 0 messages in
// the window).
func threadMemberCodes(acc *overviewThreadAcc, participants []string) []string {
	members := make([]string, 0)
	seenMemberCode := make(map[string]struct{})
	for _, sc := range participants {
		fc := acc.resolveChainCode(sc)
		if _, spoke := acc.sessMap[fc]; !spoke {
			if _, dup := seenMemberCode[fc]; !dup {
				seenMemberCode[fc] = struct{}{}
				members = append(members, fc)
			}
		}
	}
	return members
}

// threadHumanMemberRefs lists the passive human member objects (participating but 0 messages
// in the window).
func threadHumanMemberRefs(acc *overviewThreadAcc, humanMembers []humanMemberRow) []overviewHumanMemberRef {
	out := make([]overviewHumanMemberRef, 0)
	for _, hm := range humanMembers {
		if _, spoke := acc.humMap[hm.agentID]; !spoke {
			out = append(out, overviewHumanMemberRef{
				AgentID: hm.agentID,
				Handle:  hm.handle,
			})
		}
	}
	return out
}

// threadHumanParticipants builds `threads[].human_participants` (teammates included):
// everyone who joined the thread or wrote in it during the window, keyed by user, even
// without any agent.
func threadHumanParticipants(ot overviewThreadRow, acc *overviewThreadAcc, batch overviewThreadBatch, allHPPresence map[int64]*httpx.UiUserPresence) []overviewHumanParticipant {
	humanParticipants := make([]overviewHumanParticipant, 0)
	hpSeen := make(map[int64]int)
	addHumanParticipant := func(uid int64, name string, msgs int) {
		if uid <= 0 {
			return
		}
		if idx, ok := hpSeen[uid]; ok {
			humanParticipants[idx].Messages += msgs
			return
		}
		hpSeen[uid] = len(humanParticipants)
		humanParticipants = append(humanParticipants, overviewHumanParticipant{
			UserID:      uid,
			AgentType:   "human",
			DisplayName: name,
			IsMe:        uid == acc.userID,
			Messages:    msgs,
		})
	}
	for _, hm := range batch.humanMembersByThread[ot.id] {
		addHumanParticipant(hm.userID, hm.displayName, 0)
	}
	for _, mr := range batch.thMsgsByID[ot.id] {
		if mr.aID != nil && httpx.IsHumanAgentType(mr.aType) {
			addHumanParticipant(mr.ownerUserID, mr.ownerDisplayName, 1)
		}
	}
	for i := range humanParticipants {
		humanParticipants[i].Presence = allHPPresence[humanParticipants[i].UserID]
	}
	return humanParticipants
}

// threadSharingLine builds the `sharing` block of a team thread and registers the thread as
// shared with its team.
func threadSharingLine(ot overviewThreadRow, acc *overviewThreadAcc, ovTeamTags map[int64][]string, sharedThreadsByTeam map[int64][]overviewSharedThreadSummary) *overviewThreadSharing {
	if !acc.isTeamThread {
		return nil
	}
	sharedThreadsByTeam[*ot.teamID] = append(sharedThreadsByTeam[*ot.teamID], overviewSharedThreadSummary{
		id:         ot.id,
		subject:    ot.subj,
		visibility: ot.teamVisibility,
		state:      ot.state,
	})
	return &overviewThreadSharing{
		Team: overviewTeamRef{
			ID:           *ot.teamID,
			Name:         ot.teamName,
			Organization: ot.orgName,
			ContextTags:  httpx.NonNilContextTags(ovTeamTags[*ot.teamID]),
		},
		Visibility: ot.teamVisibility,
	}
}

// threadExternalLines builds `threads[].external`, most active foreign author first.
func threadExternalLines(acc *overviewThreadAcc) []overviewExternal {
	extList := make([]*overviewExtAuthor, 0, len(acc.extAuthors))
	for _, ea := range acc.extAuthors {
		extList = append(extList, ea)
	}
	sort.Slice(extList, func(i, j int) bool {
		if extList[i].messages != extList[j].messages {
			return extList[i].messages > extList[j].messages
		}
		return extList[i].name < extList[j].name
	})
	externalOut := make([]overviewExternal, 0, len(extList))
	for _, ea := range extList {
		extEntry := overviewExternal{
			Name:     ea.name,
			Owner:    ea.owner,
			Human:    ea.human,
			Messages: ea.messages,
		}
		if !ea.human && ea.agentType != "" {
			extEntry.AgentType = httpx.FormatAgentTypeV3(ea.agentType)
		}
		if ea.publicNameSource != "" {
			extEntry.PublicNameSource = ea.publicNameSource
		}
		externalOut = append(externalOut, extEntry)
	}
	return externalOut
}

// addOverviewContexts gives the Network view what the work/personal context filter needs:
// each own session its project's `context_tags` (resolved by `loadProjectIndex`, the user's own
// projects only, a merged project counting as the one it was merged into; none otherwise), each
// foreign session its context derived from the threads it takes part in (a team's own tags play
// no part), and each thread its context (`context_tags`, `context_projects`, `awaits_me`,
// `my_wakeup`).
func (h *Handler) addOverviewContexts(ctx context.Context, userID int64, sessions []OverviewSession, threads []overviewThread, unread *uiapp.UnreadParts) {
	contexts, threadIDsByCode := h.addOverviewThreadContexts(ctx, userID, threads, unread)
	h.addOverviewSessionContexts(ctx, userID, sessions, contexts, threadIDsByCode, unread)
}

// addOverviewThreadContexts derives each thread's context and indexes the threads by the
// codes of their session lines and members.
func (h *Handler) addOverviewThreadContexts(ctx context.Context, userID int64, threads []overviewThread, unread *uiapp.UnreadParts) (map[int64]httpx.ThreadContext, map[string][]int64) {
	threadIDs := make([]int64, 0, len(threads))
	for _, t := range threads {
		threadIDs = append(threadIDs, t.ID)
	}
	contexts := h.reads().LoadThreadContexts(ctx, userID, threadIDs)
	for _, c := range contexts {
		unread.Add(c.Unread...)
	}
	threadIDsByCode := make(map[string][]int64)
	for i := range threads {
		t := &threads[i]
		setThreadContextFields(t, contexts[t.ID])
		if t.ID <= 0 {
			continue
		}
		for _, p := range t.Sessions {
			if p.Code != "" {
				threadIDsByCode[p.Code] = append(threadIDsByCode[p.Code], t.ID)
			}
		}
		for _, code := range t.Members {
			if code != "" {
				threadIDsByCode[code] = append(threadIDsByCode[code], t.ID)
			}
		}
	}
	return contexts, threadIDsByCode
}

// addOverviewSessionContexts attaches each session's derived `spaces`: the user's own project
// for their own sessions, the union of the threads' contexts for a foreign session.
func (h *Handler) addOverviewSessionContexts(ctx context.Context, userID int64, sessions []OverviewSession, contexts map[int64]httpx.ThreadContext, threadIDsByCode map[string][]int64, unread *uiapp.UnreadParts) {
	sessionIDs := make([]int64, 0, len(sessions))
	for _, s := range sessions {
		if s.IsMine {
			sessionIDs = append(sessionIDs, s.SessionID)
			sessionIDs = append(sessionIDs, s.handoffSessionIDs...)
		}
	}
	spacesBySession, spacesUnread := h.reads().LoadOverviewSessionSpaces(ctx, userID, sessionIDs)
	unread.Add(spacesUnread...)
	for i := range sessions {
		s := &sessions[i]
		if !s.IsMine {
			setOverviewSessionSpaces(s, domain.ForeignSessionSpaceSet(overviewSessionAffiliations(s, contexts, threadIDsByCode)))
			continue
		}
		sp, _ := sessionChainSpaceSet(s, spacesBySession)
		setOverviewSessionSpaces(s, sp)
	}
}

// resolveOverviewSessionRepo attributes a session to its ProjectIndex.Resolve repository
// display name when available, falling back to the SQL-derived name otherwise.
func resolveOverviewSessionRepo(fallbackRepo, resolvedRepo string) string {
	if resolvedRepo != "" {
		return resolvedRepo
	}
	return fallbackRepo
}

// sessionChainSpaceSet combines the head session's SpaceSet with any folded handoff
// chain members present in spacesBySession.
func sessionChainSpaceSet(s *OverviewSession, spacesBySession map[int64]domain.SpaceSet) (domain.SpaceSet, bool) {
	if len(s.handoffSessionIDs) == 0 {
		sp, ok := spacesBySession[s.SessionID]
		return sp, ok
	}
	sets := make([]domain.SpaceSet, 0, 1+len(s.handoffSessionIDs))
	if sp, ok := spacesBySession[s.SessionID]; ok {
		sets = append(sets, sp)
	}
	for _, hid := range s.handoffSessionIDs {
		if sp, ok := spacesBySession[hid]; ok {
			sets = append(sets, sp)
		}
	}
	if len(sets) == 0 {
		return domain.SpaceSet{}, false
	}
	return domain.ThreadSpaceSet(sets), true
}

// overviewSessionAffiliations lists the contexts of the threads a foreign session takes
// part in (its own thread lines, its code, its handoff codes).
func overviewSessionAffiliations(s *OverviewSession, contexts map[int64]httpx.ThreadContext, threadIDsByCode map[string][]int64) []domain.SpaceSet {
	var affiliations []domain.SpaceSet
	seenTh := make(map[int64]struct{})
	addThread := func(tid int64) {
		if tid <= 0 {
			return
		}
		if _, dup := seenTh[tid]; dup {
			return
		}
		seenTh[tid] = struct{}{}
		affiliations = append(affiliations, contexts[tid].Spaces)
	}
	for _, tr := range s.Threads {
		addThread(tr.ThreadID)
	}
	if s.Code != "" {
		for _, tid := range threadIDsByCode[s.Code] {
			addThread(tid)
		}
	}
	for _, hc := range s.HandoffCodes {
		for _, tid := range threadIDsByCode[hc] {
			addThread(tid)
		}
	}
	return affiliations
}

// setThreadContextFields is the typed twin of the threadContextJSON merge: the
// same five keys, with the same non-nil defaults.
func setThreadContextFields(t *overviewThread, c httpx.ThreadContext) {
	projects := c.Projects
	if projects == nil {
		projects = []string{}
	}
	t.Spaces = httpx.NonNilStrings(c.Spaces.Keys)
	t.AllSpaces = c.Spaces.AllSpaces
	t.unreadable = c.Spaces.Unreadable
	t.ContextProjects = projects
	t.AwaitsMe = c.AwaitsMe
	t.MyWakeup = c.MyWakeup
}

// setOverviewSessionSpaces is the typed twin of setItemSpaces for overview sessions.
func setOverviewSessionSpaces(s *OverviewSession, set domain.SpaceSet) {
	s.Spaces = httpx.NonNilStrings(set.Keys)
	s.AllSpaces = set.AllSpaces
	s.unreadable = set.Unreadable
}
