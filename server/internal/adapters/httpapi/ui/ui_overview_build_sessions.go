package ui

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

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
	liveLauncherByHead    map[int64]int64
	launcherByHead        map[int64]int64
	workBySession         map[int64][]domain.WorkBucket
	workBuckets           int
	workMembers           map[int64][]int64
	listening             *int
	busy                  *int
	silent                *int
}

func (h *Handler) loadOverviewSessions(ctx context.Context, actor domain.Actor, availData overviewSharingData, now, presenceCut, windowStart, recentCutoff time.Time, allTime bool, repoSlots map[string]int, repoColors map[string]string, workBuckets int) (sessionsOut []OverviewSession, listeningCount, busyCount, silentCount int, resolveChainCode func(string) string) {
	// Load open sessions (alive within silent_dead_min or active in window)
	// plus ended sessions that had non-system messages in the window.
	codeToHeadCode := make(map[string]string)
	resolveChainCode = func(code string) string {
		if hc, ok := codeToHeadCode[code]; ok && hc != "" {
			return hc
		}
		return code
	}
	if h.deps.UI == nil {
		return sessionsOut, listeningCount, busyCount, silentCount, resolveChainCode
	}
	bundle, err := h.deps.UI.LoadOverviewSessionsBundle(ctx, uiports.UIOverviewSessionsBundleRequest{
		UserID:          actor.UserID,
		Now:             now,
		PresenceCut:     presenceCut,
		WindowStart:     windowStart,
		RecentCutoff:    recentCutoff,
		AllTime:         allTime,
		WorkWindowStart: domain.OverviewWorkWindowStart(now, workBuckets),
		WorkBuckets:     workBuckets,
	})
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "overview sessions bundle unavailable", "err", err)
		}
		return sessionsOut, listeningCount, busyCount, silentCount, resolveChainCode
	}
	sList, sids := overviewSessRowsFromPort(bundle.Sessions)
	b := h.newOverviewSessionBuildFromBundle(ctx, actor, availData, now, repoSlots, repoColors, workBuckets, &listeningCount, &busyCount, &silentCount, bundle, sList, sids, codeToHeadCode)
	for _, sr := range sList {
		// Emit one node per handoff chain (the head session).
		if b.fold.Head[sr.id] != sr.id {
			continue
		}
		sessionsOut = append(sessionsOut, b.buildOverviewSessionEntry(sr))
	}

	return sessionsOut, listeningCount, busyCount, silentCount, resolveChainCode
}

func overviewSessRowsFromPort(rows []uiports.UIOverviewSessionRow) ([]overviewSessRow, []int64) {
	sList := make([]overviewSessRow, 0, len(rows))
	sids := make([]int64, 0, len(rows))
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
			spawnParentID:    r.SpawnParentID,
			handoffNoteChars: r.HandoffNoteChars,
			handoffState:     r.HandoffState,
			accountType:      r.AccountType,
			promptCacheTTL:   r.PromptCacheTTL,
			lastCacheWrite5m: r.LastCacheWrite5m,
			lastCacheWrite1h: r.LastCacheWrite1h,
		}
		sList = append(sList, sr)
		sids = append(sids, sr.id)
	}
	return sList, sids
}

func (h *Handler) newOverviewSessionBuildFromBundle(
	ctx context.Context,
	actor domain.Actor,
	availData overviewSharingData,
	now time.Time,
	repoSlots map[string]int,
	repoColors map[string]string,
	workBuckets int,
	listening, busy, silent *int,
	bundle uiports.UIOverviewSessionsBundle,
	sList []overviewSessRow,
	sids []int64,
	codeToHeadCode map[string]string,
) *overviewSessionBuild {
	b := &overviewSessionBuild{
		actor: actor, now: now, availData: availData,
		repoSlots: repoSlots, repoColors: repoColors,
		listening: listening, busy: busy, silent: silent,
		workBuckets:           workBuckets,
		deliveryStates:        bundle.DeliveryStates,
		foreignSessPubNames:   bundle.ForeignPublicNames,
		levelOverridesByOwner: bundle.LevelOverrides,
		levelChoicesByOwner:   bundle.LevelChoices,
		requestedLevels:       bundle.RequestedLevels,
	}
	if len(bundle.SessionProjects) > 0 {
		b.resolvedRepos = make(map[int64]string, len(bundle.SessionProjects))
		for id, p := range bundle.SessionProjects {
			if key := domain.ProjectIslandKey(p); key != "" {
				b.resolvedRepos[id] = key
			}
		}
	}
	b.declaredModels = make(map[httpx.MachineToolKey][]httpx.DeclaredModelWindow, len(bundle.DeclaredModels))
	for _, row := range bundle.DeclaredModels {
		if parsed := httpx.ParseDeclaredModelsJSON(row.ModelsRaw); len(parsed) > 0 {
			b.declaredModels[httpx.MachineToolKey{MachineID: row.MachineID, Tool: row.Tool}] = parsed
		}
	}
	b.toolOutages = make(map[httpx.ToolOutageKey]domain.ToolOutage, len(bundle.ToolOutages))
	for _, row := range bundle.ToolOutages {
		b.toolOutages[httpx.ToolOutageKey{MachineID: row.MachineID, Tool: row.Tool}] = domain.ToolOutage{
			MachineID: row.MachineID,
			Tool:      row.Tool,
		}
	}
	if h.deps.HasOrchestration && len(sids) > 0 {
		b.presences = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, sids)
	}
	b.fold, b.codeByID = foldOverviewSessions(sList, sids, bundle.LauncherNodes, codeToHeadCode)
	graph := buildOverviewLauncherGraph(sList, bundle.LauncherNodes)
	b.liveLauncherByHead = overviewLauncherByHead(sList, b.fold, graph, true)
	b.launcherByHead = overviewLauncherByHead(sList, b.fold, graph, false)
	b.workMembers = overviewChainMembers(sList, b.fold, graph.precedent)
	b.workBySession = buildOverviewSessionWorkMap(bundle.WorkBuckets, workBuckets)
	sessCountsByID := buildOverviewSessionCountsMap(bundle.ThreadCounts, len(sids))
	b.headMsgCount, b.headRecentCount, b.headThreadCounts, b.headStartedAt = accumulateOverviewChainCounts(sList, sessCountsByID, b.fold)
	return b
}

func buildOverviewSessionCountsMap(rows []uiports.UIOverviewSessionThreadCountRow, capHint int) map[int64][]overviewSessThCount {
	sessCountsByID := make(map[int64][]overviewSessThCount, capHint)
	for _, row := range rows {
		sessCountsByID[row.SessionID] = append(sessCountsByID[row.SessionID], overviewSessThCount{
			threadID: row.ThreadID,
			count:    row.Count,
			recent:   row.Recent,
		})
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
	var formerIDs []int64
	if isOwned {
		formerIDs = b.fold.Folded[sr.id]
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
		LiveLauncherCode:  httpx.NullableStrPtr(b.codeByID[b.liveLauncherByHead[sr.id]]),
		LiveLauncherID:    b.liveLauncherByHead[sr.id],
		LauncherCode:      httpx.NullableStrPtr(b.codeByID[b.launcherByHead[sr.id]]),
		LauncherID:        b.launcherByHead[sr.id],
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
		HandoffSessionIDs: formerIDs,
		handoffSessionIDs: b.fold.Folded[sr.id],
		PublicNameSource:  vf.pubSrcVal,
		Handoff:           domain.PulseHandoffOf(domain.HandoffState(sr.handoffState)),
		HandingOver:       domain.IsSessionHandingOver(sr.endedAt != nil, domain.HandoffState(sr.handoffState)),
	}
	if sr.spawnParentID != nil {
		sessEntry.SpawnParentID = *sr.spawnParentID
	}
	sessEntry.ContextHalfHours = make([]*int64, len(sessEntry.WorkHalfHours))
	if isOwned {
		sessEntry.ContextHalfHours = domain.OwnedChainContextSeries(b.workBuckets, b.workBySession, sr.ownerUserID, b.workMembers[sr.id])
		sessEntry.HandoffNoteChars = sr.handoffNoteChars
		sessEntry.CacheLifetime = overviewCacheLifetime(sr)
	}
	sessEntry.applyQuadruplet(isOwned, sr.machine, sr.toolAccountID, sr.accountProvider, sr.accountLabel, nil)
	return sessEntry
}

func overviewCacheLifetime(row overviewSessRow) *apiv3.SessionCacheLifetime {
	lifetime := domain.ActiveModelCatalog().SessionCacheLifetime(domain.CacheLifetimeInput{
		Tool: row.agentType, Provider: row.accountProvider, Access: row.accountType,
		Requested:   row.promptCacheTTL,
		LastWrite5m: row.lastCacheWrite5m, LastWrite1h: row.lastCacheWrite1h,
	})
	return &lifetime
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
	if !domain.HasProjectName(repo) {
		return 0
	}
	slot, _ := domain.ProjectColor(repo, b.repoSlots, b.repoColors)
	return slot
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
	if !isOwned {
		return nil
	}
	if _, hex := domain.ProjectColor(b.effectiveRepo(sr), b.repoSlots, b.repoColors); hex != "" {
		return &hex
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
			if fc := b.codeByID[fid]; fc != "" && fc != sr.code && !slices.Contains(handoffCodes, fc) {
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
