package ui

import (
	"context"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func (h *Handler) overviewWindowBounds(ctx context.Context, actor domain.Actor, windowH int, now time.Time, allTime bool) (windowStart time.Time, bucketMin, buckets int, sinceVal *string) {
	if allTime {
		var firstMsg *time.Time
		if h.deps.UI != nil && actor.UserID > 0 {
			firstMsg, _ = h.deps.UI.GetOverviewFirstMessageAt(ctx, actor.UserID)
		}
		today := now.UTC().Truncate(24 * time.Hour)
		startDay := today
		if firstMsg != nil && !firstMsg.IsZero() {
			fmDay := firstMsg.UTC().Truncate(24 * time.Hour)
			if fmDay.Before(startDay) {
				startDay = fmDay
			}
		}
		windowStart = startDay
		bucketMin = 1440
		buckets = int(today.Sub(startDay)/(24*time.Hour)) + 1
		if buckets < 1 {
			buckets = 1
		}
		sinceVal = httpx.PtrOf(windowStart.Format(time.RFC3339))
	} else {
		windowStart, bucketMin, buckets, sinceVal = computeOverviewPeriod(now, windowH)
	}
	return windowStart, bucketMin, buckets, sinceVal
}

func (h *Handler) loadOverviewWindowSeries(ctx context.Context, actor domain.Actor, series []int, windowStart time.Time, buckets, bucketMin int) ([]int, int) {
	totalMsgs := 0
	if h.deps.UI == nil {
		return series, totalMsgs
	}
	if rows, err := h.deps.UI.ListOverviewWindowSeriesBuckets(ctx, actor.UserID, windowStart, buckets, bucketMin); err == nil {
		for _, row := range rows {
			idx := row.Bucket
			if idx < 0 {
				idx = 0
			}
			if idx >= buckets {
				idx = buckets - 1
			}
			series[idx] += row.Count
			totalMsgs += row.Count
		}
	}
	return series, totalMsgs
}

func (h *Handler) loadRepoColorSlots(ctx context.Context, userID int64) (map[string]int, map[string]string) {
	repoSlots := make(map[string]int)
	repoColors := make(map[string]string)
	if h.deps.UI == nil {
		return repoSlots, repoColors
	}
	if rows, err := h.deps.UI.ListRepoColorSlots(ctx, userID); err == nil {
		for _, row := range rows {
			repoSlots[row.Repo] = row.Slot
			if row.Color != nil && *row.Color != "" {
				repoColors[row.Repo] = *row.Color
			}
		}
	}
	return repoSlots, repoColors
}

// overviewSessionBuild carries the side data of the sessions section, shared by the
// entry builder steps.
type overviewSessionBuild struct {
	actor                 domain.Actor
	now                   time.Time
	availData             overviewSharingData
	repoSlots             map[string]int
	repoColors            map[string]string
	fold                  domain.FoldResult
	codeByID              map[int64]string
	headMsgCount          map[int64]int
	headRecentCount       map[int64]int
	headThreadCounts      map[int64]map[int64]int
	headStartedAt         map[int64]time.Time
	declaredModels        map[httpx.MachineToolKey][]httpx.DeclaredModelWindow
	toolOutages           map[httpx.ToolOutageKey]domain.ToolOutage
	presences             map[int64]ports.SessionPresence
	deliveryStates        map[int64]domain.DeliverySessionState
	foreignSessPubNames   map[int64]domain.PublicAgentName
	levelOverridesByOwner map[int64][]domain.UserLevelOverride
	levelChoicesByOwner   map[int64][]domain.LevelModelChoice
	requestedLevels       map[int64]string
	resolvedRepos         map[int64]string
	liveLauncherByHead    map[int64]string
	launcherByHead        map[int64]string
	workBySession         map[int64][]domain.WorkBucket
	workBuckets           int
	workMembers           map[int64][]int64
	listening             *int
	busy                  *int
	silent                *int
}

func (h *Handler) loadOverviewSessions(ctx context.Context, actor domain.Actor, availData overviewSharingData, now, presenceCut, windowStart, recentCutoff time.Time, allTime bool, repoSlots map[string]int, repoColors map[string]string, workBuckets int, timer *httpx.StageTimer) (sessionsOut []OverviewSession, listeningCount, busyCount, silentCount int, resolveChainCode func(string) string) {
	// Load open sessions (alive within silent_dead_min or active in window)
	// plus ended sessions that had non-system messages in the window.
	codeToHeadCode := make(map[string]string)
	resolveChainCode = func(code string) string {
		if hc, ok := codeToHeadCode[code]; ok && hc != "" {
			return hc
		}
		return code
	}
	sList, sids, machSet := h.scanOverviewSessionRows(ctx, actor, now, presenceCut, windowStart, allTime)
	b := &overviewSessionBuild{
		actor: actor, now: now, availData: availData,
		repoSlots: repoSlots, repoColors: repoColors,
		listening: &listeningCount, busy: &busyCount, silent: &silentCount,
		workBuckets: workBuckets,
	}
	h.loadOverviewSessionSideData(ctx, b, sList, sids, machSet)
	if len(sids) > 0 && actor.UserID > 0 {
		projects := h.reads().LoadOverviewSessionProjects(ctx, actor.UserID, sids)
		b.resolvedRepos = make(map[int64]string, len(projects))
		for id, p := range projects {
			if key := domain.ProjectIslandKey(p); key != "" {
				b.resolvedRepos[id] = key
			}
		}
	}
	b.fold, b.codeByID = h.loadOverviewSessionFolds(ctx, sList, sids, codeToHeadCode)
	graph := h.loadOverviewLauncherGraph(ctx, sids)
	b.liveLauncherByHead = overviewLauncherByHead(sList, b.fold, graph, b.codeByID, true)
	b.launcherByHead = overviewLauncherByHead(sList, b.fold, graph, b.codeByID, false)
	b.workMembers = overviewChainMembers(sList, b.fold, graph.precedent)
	b.workBySession = h.loadOverviewSessionWork(ctx, sids, graph.precedent, now, workBuckets)
	sessCountsByID := h.loadOverviewSessionCounts(ctx, actor, sids, windowStart, recentCutoff, allTime)
	b.headMsgCount, b.headRecentCount, b.headThreadCounts, b.headStartedAt = accumulateOverviewChainCounts(sList, sessCountsByID, b.fold)
	b.foreignSessPubNames = h.resolveOverviewForeignSessionNames(ctx, actor, sList)
	h.loadOverviewSessionLevelData(ctx, b, sList)
	for _, sr := range sList {
		// Emit one node per handoff chain (the head session).
		if b.fold.Head[sr.id] != sr.id {
			continue
		}
		sessionsOut = append(sessionsOut, b.buildOverviewSessionEntry(sr))
	}

	timer.Mark("sessions")
	return sessionsOut, listeningCount, busyCount, silentCount, resolveChainCode
}

// scanOverviewSessionRows reads the open sessions (alive within silent_dead_min or active in
// the window) plus the ended sessions that had non-system messages in the window.
func (h *Handler) scanOverviewSessionRows(ctx context.Context, actor domain.Actor, now, presenceCut, windowStart time.Time, allTime bool) (sList []overviewSessRow, sids []int64, machSet map[int64]struct{}) {
	machSet = make(map[int64]struct{})
	if h.deps.UI == nil {
		return sList, sids, machSet
	}
	if rows, err := h.deps.UI.ListOverviewSessions(ctx, actor.UserID, now, presenceCut, windowStart, allTime); err == nil {
		for _, r := range rows {
			sr := overviewSessRow{
				id:               r.ID,
				agentID:          r.AgentID,
				machineID:        r.MachineID,
				ownerUserID:      r.OwnerUserID,
				ownerDisplayName: r.OwnerDisplayName,
				code:             r.Code,
				role:             r.Role,
				handle:           r.Handle,
				agentName:        r.AgentName,
				repo:             r.Repo,
				agentType:        r.AgentType,
				startedAt:        r.StartedAt,
				endedAt:          r.EndedAt,
				lastSeenAt:       r.LastSeenAt,
				wakeMode:         r.WakeMode,
				model:            r.Model,
				reasoning:        r.Reasoning,
				delivBlocked:     r.DeliveryBlocked,
				deliverer:        r.Deliverer,
				delivererAt:      r.DelivererAt,
				heartbeatAt:      r.HeartbeatAt,
				ctxUsed:          r.ContextUsed,
				ctxMax:           r.ContextMax,
				mNature:          r.MetricNature,
				mState:           r.MetricState,
				mReason:          r.MetricReason,
				mMeasuredAt:      r.MeasuredAt,
				mMeasuredFor:     r.MeasuredFor,
				relaunchOf:       r.RelaunchOf,
				machine:          r.Machine,
				toolAccountID:    r.ToolAccountID,
				accountProvider:  r.AccountProvider,
				accountLabel:     r.AccountLabel,
				hibernated:       r.Hibernated,
				hibernatedAt:     r.HibernatedAt,
				spawnParentCode:  r.SpawnParentCode,
				handoffNoteChars: r.HandoffNoteChars,
				handoffState:     r.HandoffState,
			}
			sList = append(sList, sr)
			sids = append(sids, sr.id)
			machSet[sr.machineID] = struct{}{}
		}
	}
	return sList, sids, machSet
}

// loadOverviewSessionSideData loads the per-session readings: declared models, tool outages,
// orchestration presences and answer states.
func (h *Handler) loadOverviewSessionSideData(ctx context.Context, b *overviewSessionBuild, sList []overviewSessRow, sids []int64, machSet map[int64]struct{}) {
	machIDs := make([]int64, 0, len(machSet))
	for mid := range machSet {
		machIDs = append(machIDs, mid)
	}
	b.declaredModels = h.reads().LoadInstallationDeclaredModels(ctx, machIDs)
	b.toolOutages = h.reads().LoadActiveToolOutages(ctx, machIDs, b.now)
	if h.deps.HasOrchestration && len(sids) > 0 {
		b.presences = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, sids)
	}
	b.deliveryStates = h.reads().LoadAnswerReadings(ctx, sids)
}

// loadOverviewSessionCounts batch-loads the per-session message counts (full window plus the
// 10-minute recent window) to avoid N+1 scans.
func (h *Handler) loadOverviewSessionCounts(ctx context.Context, actor domain.Actor, sids []int64, windowStart, recentCutoff time.Time, allTime bool) map[int64][]overviewSessThCount {
	sessCountsByID := make(map[int64][]overviewSessThCount, len(sids))
	if h.deps.UI != nil && len(sids) > 0 {
		if mRows, mErr := h.deps.UI.ListOverviewSessionThreadCounts(ctx, actor.UserID, sids, windowStart, recentCutoff, allTime); mErr == nil {
			for _, row := range mRows {
				sessCountsByID[row.SessionID] = append(sessCountsByID[row.SessionID], overviewSessThCount{
					threadID: row.ThreadID,
					count:    row.Count,
					recent:   row.Recent,
				})
			}
		}
	}
	return sessCountsByID
}

// accumulateOverviewChainCounts accumulates message counts, recent counts, per-thread counts
// and the earliest started_at per chain head.
func accumulateOverviewChainCounts(sList []overviewSessRow, sessCountsByID map[int64][]overviewSessThCount, fold domain.FoldResult) (headMsgCount, headRecentCount map[int64]int, headThreadCounts map[int64]map[int64]int, headStartedAt map[int64]time.Time) {
	headMsgCount = make(map[int64]int, len(sList))
	headRecentCount = make(map[int64]int, len(sList))
	headThreadCounts = make(map[int64]map[int64]int, len(sList))
	headStartedAt = make(map[int64]time.Time, len(sList))
	for _, sr := range sList {
		headID := fold.Head[sr.id]
		if prevStart, ok := headStartedAt[headID]; !ok || sr.startedAt.Before(prevStart) {
			headStartedAt[headID] = sr.startedAt
		}
		for _, sc := range sessCountsByID[sr.id] {
			headMsgCount[headID] += sc.count
			headRecentCount[headID] += sc.recent
			if headThreadCounts[headID] == nil {
				headThreadCounts[headID] = make(map[int64]int)
			}
			headThreadCounts[headID][sc.threadID] += sc.count
		}
	}
	return headMsgCount, headRecentCount, headThreadCounts, headStartedAt
}

// resolveOverviewForeignSessionNames resolves the public names of the sessions of other
// users (non-human, non-guest agents).
func (h *Handler) resolveOverviewForeignSessionNames(ctx context.Context, actor domain.Actor, sList []overviewSessRow) map[int64]domain.PublicAgentName {
	var foreignSessAgentIDs []int64
	foreignSessByAgent := make(map[int64]int64)
	for _, sr := range sList {
		if sr.ownerUserID != actor.UserID && sr.agentID > 0 && !domain.IsHumanAgentType(sr.agentType) && !domain.IsGuestAgentType(sr.agentType) {
			foreignSessAgentIDs = append(foreignSessAgentIDs, sr.agentID)
			foreignSessByAgent[sr.agentID] = sr.id
		}
	}
	return h.reads().ResolvePublicAgentNames(ctx, foreignSessAgentIDs, foreignSessByAgent)
}

// loadOverviewSessionLevelData loads the level overrides, model choices and requested levels
// of the session owners.
func (h *Handler) loadOverviewSessionLevelData(ctx context.Context, b *overviewSessionBuild, sList []overviewSessRow) {
	sessOwnerIDs := make([]int64, 0, len(sList))
	sessionIDs := make([]int64, 0, len(sList))
	for _, sr := range sList {
		sessionIDs = append(sessionIDs, sr.id)
		if sr.ownerUserID > 0 {
			sessOwnerIDs = append(sessOwnerIDs, sr.ownerUserID)
		}
	}
	b.levelOverridesByOwner = h.reads().LoadUserLevelOverridesByOwners(ctx, sessOwnerIDs)
	b.levelChoicesByOwner = h.reads().LoadUserLevelModelChoicesByOwners(ctx, sessOwnerIDs)
	b.requestedLevels = h.reads().LoadOverviewRequestedLevels(ctx, sessionIDs)
}

// buildOverviewSessionEntry emits one node per handoff chain head.
func (b *overviewSessionBuild) buildOverviewSessionEntry(sr overviewSessRow) OverviewSession {
	isOwned := sr.ownerUserID == b.actor.UserID
	slot := b.sessionSlot(sr, isOwned)
	msgCnt, recentCnt, thCounts := b.sessionThreadCounts(sr)
	name := sr.role
	if name == "" {
		name = sr.code
	}
	presPtr := b.sessionPresence(sr)
	liveState, answer := b.sessionLiveState(sr, presPtr)
	hasDeliverer := httpx.SessionHasActivePushDeliverer(b.now, sr.endedAt, sr.deliverer, sr.delivererAt, sr.heartbeatAt, presPtr)
	warningVal := b.sessionWarningCode(sr, isOwned, hasDeliverer)
	presVal, presNote, lastPulseAt, inTurn := b.sessionPresenceFields(sr, presPtr, isOwned)
	wakeMode := sr.wakeMode
	if wakeMode == "" {
		wakeMode = domain.WakeModePush
	}
	vf := b.sessionViewerFields(sr, isOwned, inTurn)
	sessLiaisons := b.availData.liaisonsBySession[sr.id]
	if sessLiaisons == nil {
		sessLiaisons = make([]overviewSessionLiaison, 0)
	}
	colorHexVal := b.sessionColorHex(sr, isOwned)
	chainCode, handoffCodes, chainStarted := b.sessionChainFields(sr, isOwned)
	var level *domain.CognitiveLevel
	if vf.levelVal != nil {
		l := domain.CognitiveLevel(*vf.levelVal)
		level = &l
	}
	sessEntry := OverviewSession{
		SessionID:         sr.id,
		Code:              sr.code,
		Role:              httpx.NullableStrPtr(sr.role),
		Name:              name,
		Presence:          presVal,
		PresenceNote:      presNote,
		Metrics:           vf.metricsVal,
		Model:             vf.modelVal,
		Effort:            vf.effortVal,
		Level:             level,
		RequestedLevel:    httpx.NullableStrPtr(b.requestedLevels[sr.id]),
		InTurn:            inTurn,
		WarningCode:       warningVal,
		AgentHandle:       vf.agentHandleVal,
		AgentName:         vf.agentNameVal,
		OwnerDisplayName:  sr.ownerDisplayName,
		IsMine:            isOwned,
		Repo:              vf.repoVal,
		AgentType:         sr.agentType,
		ColorSlot:         slot,
		ColorHex:          colorHexVal,
		Liaisons:          sessLiaisons,
		State:             liveState,
		Answer:            httpx.SessionAnswerJSON(answer),
		Hibernated:        sr.hibernated,
		HibernatedAt:      httpx.NullableTimeStr(sr.hibernatedAt),
		SpawnParentCode:   sr.spawnParentCode,
		LiveLauncherCode:  httpx.NullableStrPtr(b.liveLauncherByHead[sr.id]),
		LauncherCode:      httpx.NullableStrPtr(b.launcherByHead[sr.id]),
		WorkHalfHours:     domain.OwnedChainWorkSeries(b.workBuckets, b.workBySession, sr.ownerUserID, b.workMembers[sr.id]),
		DeliveryBlocked:   vf.delivBlockedVal,
		Waiting:           nil,
		StartedAt:         chainStarted.UTC().Format(time.RFC3339Nano),
		EndedAt:           httpx.NullableTimeStr(sr.endedAt),
		WakeMode:          wakeMode,
		LastPulseAt:       httpx.NullableTimeStr(lastPulseAt),
		WaitingUntil:      nil,
		LastSeenAt:        sr.lastSeenAt.UTC().Format(time.RFC3339Nano),
		Messages:          msgCnt,
		Recent:            recentCnt,
		Threads:           thCounts,
		HandedOff:         b.fold.HandedOff[sr.id],
		Chain:             chainCode,
		HandoffCodes:      handoffCodes,
		handoffSessionIDs: b.fold.Folded[sr.id],
		PublicNameSource:  vf.pubSrcVal,
		Handoff:           domain.PulseHandoffOf(domain.HandoffState(sr.handoffState)),
	}
	sessEntry.ContextHalfHours = make([]*int64, len(sessEntry.WorkHalfHours))
	if isOwned {
		sessEntry.ContextHalfHours = domain.OwnedChainContextSeries(b.workBuckets, b.workBySession, sr.ownerUserID, b.workMembers[sr.id])
		sessEntry.HandoffNoteChars = sr.handoffNoteChars
	}
	sessEntry.applyQuadruplet(isOwned, sr.machine, sr.toolAccountID, sr.accountProvider, sr.accountLabel, nil)
	return sessEntry
}

// sessionSlot assigns the repo color slot of an owned session, deriving it from
// the island key when the repo has none persisted yet.
func (b *overviewSessionBuild) effectiveRepo(sr overviewSessRow) string {
	return resolveOverviewSessionRepo(sr.repo, b.resolvedRepos[sr.id])
}

func (b *overviewSessionBuild) sessionSlot(sr overviewSessRow, isOwned bool) int {
	if !isOwned {
		return 0
	}
	repo := b.effectiveRepo(sr)
	if slot, ok := b.repoSlots[repo]; ok {
		return slot
	}
	if repo != "" && repo != "aucun" {
		// No persisted slot yet (a repository without a project sheet never
		// gets one): derive the slot from the island key, stable from one
		// display to the next and mostly distinct between such repositories.
		// A read never writes; registered projects get their color on the
		// write paths (first session, project approval).
		return domain.RepoColorSlotFromKey(repo)
	}
	return 0
}

// sessionThreadCounts reads the chain head's message counts as a sorted thread list.
func (b *overviewSessionBuild) sessionThreadCounts(sr overviewSessRow) (msgCnt, recentCnt int, thCounts []overviewSessionThread) {
	msgCnt = b.headMsgCount[sr.id]
	recentCnt = b.headRecentCount[sr.id]
	thMap := b.headThreadCounts[sr.id]
	thKeys := make([]int64, 0, len(thMap))
	for tid := range thMap {
		thKeys = append(thKeys, tid)
	}
	sort.Slice(thKeys, func(i, j int) bool { return thKeys[i] < thKeys[j] })
	thCounts = make([]overviewSessionThread, 0, len(thKeys))
	for _, tid := range thKeys {
		thCounts = append(thCounts, overviewSessionThread{ThreadID: tid, Messages: thMap[tid]})
	}
	return msgCnt, recentCnt, thCounts
}

// sessionPresence returns the session's presence, if any.
func (b *overviewSessionBuild) sessionPresence(sr overviewSessRow) *ports.SessionPresence {
	if p, ok := b.presences[sr.id]; ok {
		cp := p
		return &cp
	}
	return nil
}

// sessionLiveState computes the answer rule's verdict and updates the live-state counts. A
// hibernated session sleeps awaiting wake-up: it is neither busy, listening nor unreachable —
// unless its subscription cannot serve it, which the answer rule decides (#895).
func (b *overviewSessionBuild) sessionLiveState(sr overviewSessRow, presPtr *ports.SessionPresence) (domain.SessionState, domain.SessionAnswer) {
	_, hasOutage := b.toolOutages[httpx.ToolOutageKey{
		MachineID: sr.machineID,
		Tool:      strings.ToLower(strings.TrimSpace(sr.agentType)),
	}]
	answer := httpx.SessionAnswer(b.now, httpx.AnswerInputFor(httpx.SessionLiveStateInput{
		EndedAt: sr.endedAt, Deliverer: sr.deliverer, HeartbeatAt: sr.heartbeatAt,
		LastSeenAt: &sr.lastSeenAt, Presence: presPtr,
		HasDisconnection: hasOutage, DeliveryBlocked: httpx.DerefStrPtr(sr.delivBlocked),
		Hibernated: sr.hibernated,
	}, b.deliveryStates[sr.id]))
	liveState := answer.State
	if sr.endedAt == nil && !sr.hibernated {
		switch liveState {
		case "busy", "working":
			*b.busy++
		case "listening":
			*b.listening++
		case "unreachable", domain.SessionStateWillNotAnswer:
			*b.silent++
		}
	}
	return liveState, answer
}

// sessionWarningCode: the no-active-deliverer warning of an owned live session.
func (b *overviewSessionBuild) sessionWarningCode(sr overviewSessRow, isOwned, hasDeliverer bool) *string {
	return httpx.SessionWarningCodePtr(domain.SessionWarningInput{
		Owned:        isOwned,
		Ended:        sr.endedAt != nil,
		Hibernated:   sr.hibernated,
		HasDeliverer: hasDeliverer,
	})
}

// sessionPresenceFields extracts the presence fields of the entry.
func (b *overviewSessionBuild) sessionPresenceFields(sr overviewSessRow, presPtr *ports.SessionPresence, isOwned bool) (presVal, presNote *string, lastPulseAt *time.Time, inTurn *bool) {
	if presPtr != nil {
		presVal = httpx.NullableStrPtr(presPtr.Presence)
		if isOwned {
			presNote = httpx.NullableStrPtr(presPtr.PresenceNote)
		}
		lastPulseAt = presPtr.LastPulseAt
		inTurn = presPtr.InTurn
	}
	return presVal, presNote, lastPulseAt, inTurn
}

// overviewSessionViewer holds the owned/foreign-dependent fields of a session entry.
type overviewSessionViewer struct {
	metricsVal      httpx.SessionMetricsView
	modelVal        *string
	effortVal       *string
	levelVal        *string
	agentHandleVal  string
	agentNameVal    string
	pubSrcVal       *string
	repoVal         string
	delivBlockedVal *string
}

// sessionViewerFields fills the fields that depend on whether the viewer owns the session:
// owner-private machine/subscription details never reach a foreign session.
func (b *overviewSessionBuild) sessionViewerFields(sr overviewSessRow, isOwned bool, inTurn *bool) overviewSessionViewer {
	var vf overviewSessionViewer
	if isOwned {
		vf.metricsVal = httpx.BuildSessionMetricsView(b.now, httpx.SessionMetricsInput{
			Model:          sr.model,
			AgentType:      sr.agentType,
			ContextUsed:    sr.ctxUsed,
			ContextMax:     sr.ctxMax,
			Nature:         sr.mNature,
			State:          sr.mState,
			Reason:         sr.mReason,
			MeasuredAt:     sr.mMeasuredAt,
			MeasuredFor:    sr.mMeasuredFor,
			EndedAt:        sr.endedAt,
			InTurn:         inTurn,
			LastSeenAt:     &sr.lastSeenAt,
			DeclaredModels: httpx.LookupDeclaredModelsForSession(b.declaredModels, sr.machineID, sr.agentType),
		})
		vf.modelVal = sr.model
		vf.effortVal = sr.reasoning
		vf.levelVal = httpx.ResolvedSessionLevelPtr(sr.agentType, sr.model, httpx.EffortStringFromVal(sr.reasoning), b.levelChoicesByOwner[sr.ownerUserID], b.levelOverridesByOwner[sr.ownerUserID])
		vf.agentHandleVal = sr.handle
		vf.agentNameVal = sr.agentName
		vf.repoVal = b.effectiveRepo(sr)
		vf.delivBlockedVal = sr.delivBlocked
		return vf
	}
	if pn, ok := b.foreignSessPubNames[sr.agentID]; ok {
		vf.agentHandleVal = pn.Name
		vf.agentNameVal = pn.Name
		vf.pubSrcVal = &pn.Source
	} else {
		pn := domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
			OwnerDisplayName: sr.ownerDisplayName,
			AgentType:        sr.agentType,
		})
		vf.agentHandleVal = pn.Name
		vf.agentNameVal = pn.Name
		vf.pubSrcVal = &pn.Source
	}
	vf.repoVal = ""
	return vf
}

// sessionColorHex returns the custom repo color of an owned session, when set.
func (b *overviewSessionBuild) sessionColorHex(sr overviewSessRow, isOwned bool) *string {
	if isOwned {
		if c, ok := b.repoColors[b.effectiveRepo(sr)]; ok {
			return &c
		}
	}
	return nil
}

// sessionChainFields resolves the chain code, the folded handoff codes and the chain start.
func (b *overviewSessionBuild) sessionChainFields(sr overviewSessRow, isOwned bool) (chainCode string, handoffCodes []string, chainStarted time.Time) {
	handoffCodes = make([]string, 0)
	if isOwned {
		chainCode = b.codeByID[b.fold.Root[sr.id]]
		if chainCode == "" {
			chainCode = sr.code
		}
		foldedIDs := b.fold.Folded[sr.id]
		handoffCodes = make([]string, 0, len(foldedIDs))
		for _, fid := range foldedIDs {
			if fc := b.codeByID[fid]; fc != "" {
				handoffCodes = append(handoffCodes, fc)
			}
		}
	}
	chainStarted = b.headStartedAt[sr.id]
	if chainStarted.IsZero() {
		chainStarted = sr.startedAt
	}
	return chainCode, handoffCodes, chainStarted
}
