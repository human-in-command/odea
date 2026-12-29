package session

import (
	"context"
	"fmt"
	"net/http"
	sessionports "odea/server/internal/ports/session"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type pulseSessionContext struct {
	now            time.Time
	isOwned        bool
	agentType      string
	machineID      int64
	thCount        int
	hasOutage      bool
	discoObj       *pulseDisconnectionJSON
	presences      map[int64]ports.SessionPresence
	sessSpaces     map[int64]domain.SpaceSet
	declaredModels map[httpx.MachineToolKey][]httpx.DeclaredModelWindow
	// One grouped read for the whole pulse (#895): the subscription each session
	// draws on.
	deliveryStates map[int64]domain.DeliverySessionState
	activities     map[int64]*apiv3.PulseSessionActivity
}

func rankPulseAgentState(states []domain.SessionState) domain.SessionState {
	order := []domain.SessionState{
		domain.SessionStateListening,
		domain.SessionStateBusy,
		domain.SessionStateWillNotAnswer,
		domain.SessionStateHibernated,
		domain.SessionStateUnreachable,
		domain.SessionStateInactive,
	}
	present := make(map[domain.SessionState]struct{}, len(states))
	for _, st := range states {
		present[st] = struct{}{}
	}
	for _, candidate := range order {
		if _, ok := present[candidate]; ok {
			return candidate
		}
	}
	return domain.SessionStateNoSession
}

func deliveryBlockedToJSON(reason *string, since *time.Time) *pulseDeliveryBlockedJSON {
	if reason == nil || strings.TrimSpace(*reason) == "" {
		return nil
	}
	return &pulseDeliveryBlockedJSON{
		Reason: strings.TrimSpace(*reason),
		Since:  httpx.NullableTimeStr(since),
	}
}
func (h *Handler) handlePulseParity(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	// Access comes before any pulse read.
	threadID, err := h.pulseThreadFilter(r, actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	machineFilter := strings.TrimSpace(r.URL.Query().Get("machine"))
	agentFilter := strings.TrimSpace(r.URL.Query().Get("agent"))
	projectFilter := strings.TrimSpace(r.URL.Query().Get("project"))
	allScope := parsePulseBool(r.URL.Query().Get("all"))
	scope := resolvePulseScopeParam(projectFilter, allScope)
	limit := parsePulseLimit(r.URL.Query().Get("limit"))

	items := make([]pulseAgentItemJSON, 0)
	byMachine := make(map[string]*pulseMachineJSON)
	machOrder := make([]string, 0)
	trees := make([]apiv3.PulsePersonTree, 0)
	var (
		scopeProject            *string
		hiddenListeningSessions *int
		scheduledWakeups        []apiv3.PulseScheduledWakeup
	)

	var unreadParts []apiv3.UnreadPart
	if h.deps.Sessions != nil {
		snap, err := h.deps.Sessions.GetPulseSnapshot(r.Context(), actor.UserID, threadID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("read the pulse: %w", err))
			return
		}
		unread := sessionapp.NewUnreadParts(h.deps.Logger)
		var built pulseBuiltState
		items, byMachine, machOrder, built = h.assemblePulseItems(r.Context(), actor, contextMode, machineFilter, agentFilter, now, snap, unread)
		treeRes := h.assemblePulseTrees(r.Context(), actor, scope, projectFilter, snap, built, unread)
		trees = treeRes.Trees
		if treeRes.Filtered && treeRes.ScopeProject != "" {
			sp := treeRes.ScopeProject
			hl := treeRes.HiddenListeningSessions
			scopeProject = &sp
			hiddenListeningSessions = &hl
		}
		scheduledWakeups = h.assemblePulseScheduledWakeups(r.Context(), actor, contextMode, scope, projectFilter, threadID, now, built, treeRes, unread)
		unreadParts = append(snap.Unread, unread.List()...)
	}

	total := len(items)
	hasMore := false
	if limit > 0 && len(items) > limit {
		items = items[:limit]
		hasMore = true
	}
	machinesOut := make([]pulseMachineJSON, 0, len(machOrder))
	for _, m := range machOrder {
		machinesOut = append(machinesOut, *byMachine[m])
	}
	httpx.WriteJSON(w, http.StatusOK, pulseResponseJSON{
		Items:                   items,
		Total:                   total,
		HasMore:                 hasMore,
		NextCursor:              nil,
		Machines:                machinesOut,
		Trees:                   trees,
		Scope:                   scope,
		ScopeProject:            scopeProject,
		HiddenListeningSessions: hiddenListeningSessions,
		ScheduledWakeups:        scheduledWakeups,
		WindowS:                 45,
		ExpireAfterH:            720,
		SessionsByType:          pulseSessionsByTypeJSON{ZCode: pulseZCodeSessionLimitsJSON{InactiveAfterMin: 60.0, ExpireAfterH: 720.0}},
		Unread:                  unreadParts,
	})
}
func parsePulseLimit(raw string) int {
	rawLimit := strings.TrimSpace(raw)
	if rawLimit == "" {
		return 0
	}
	if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 {
		return n
	}
	return 0
}

func (h *Handler) assemblePulseItems(ctx context.Context, actor domain.Actor, contextMode, machineFilter, agentFilter string, now time.Time, snap sessionapp.PulseSnapshot, unread *sessionapp.UnreadParts) ([]pulseAgentItemJSON, map[string]*pulseMachineJSON, []string, pulseBuiltState) {
	items := make([]pulseAgentItemJSON, 0, len(snap.Agents))
	byMachine := make(map[string]*pulseMachineJSON)
	machOrder := make([]string, 0)

	declaredModels := h.reads().LoadInstallationDeclaredModels(ctx, snap.MachineIDs)
	thCountByAgent := h.countPulseAgentThreads(ctx, actor.UserID, contextMode, snap)
	endedCountByAgent := h.countPulseEndedSessions(ctx, actor.UserID, contextMode, snap, unread)

	var presences map[int64]ports.SessionPresence
	if h.deps.HasOrchestration && len(snap.AllOpenSessionIDs) > 0 {
		presences = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, snap.AllOpenSessionIDs)
	}
	toolOutages := h.reads().LoadActiveToolOutages(ctx, snap.MachineIDs, now)
	sessSpaces, sessProjects, callerProject := h.loadPulseSessionProjects(ctx, actor, snap.AllOpenSessionIDs, unread)
	deliveryStates := h.reads().LoadAnswerReadings(ctx, snap.AllOpenSessionIDs)
	activities := h.loadPulseSessionActivities(ctx, actor.UserID, now, snap, unread)
	// Space filter. An own session: its project's spaces. Another user's
	// session: like the Network view, it stays while it takes part in no thread or in
	// one thread of the visible space.
	var foreignVisible map[int64]bool
	if contextMode != domain.SpaceKeyAll {
		foreignVisible = h.deps.PulseForeignSessionsVisible(ctx, actor.UserID, snap.AllOpenSessionIDs, contextMode)
	}

	built := pulseBuiltState{
		sessProjects:  sessProjects,
		callerProject: callerProject,
		liveStates:    make(map[int64]domain.SessionState, len(snap.AllOpenSessionIDs)),
		keptSessions:  make(map[int64]bool, len(snap.AllOpenSessionIDs)),
		activities:    activities,
	}

	for _, ar := range snap.Agents {
		isOwned := ar.OwnerUserID == actor.UserID
		if !matchesPulseFilters(ar, isOwned, machineFilter, agentFilter) {
			continue
		}
		psList, keep := filterPulseOpenSessions(snap.OpenSessionsByAgent[ar.ID], contextMode, isOwned, sessSpaces, foreignVisible)
		if !keep {
			continue
		}
		if isOwned {
			machOrder = recordPulseMachineAgent(byMachine, machOrder, ar)
		}

		outage, hasOutage := toolOutages[httpx.ToolOutageKey{
			MachineID: ar.MachineID,
			Tool:      strings.ToLower(strings.TrimSpace(ar.AgentType)),
		}]
		var discoObj *pulseDisconnectionJSON
		if hasOutage && isOwned {
			discoObj = &pulseDisconnectionJSON{Text: outage.Text, Since: httpx.NullableTimeStr(outage.Since), Tool: outage.Tool, Machine: outage.Machine}
		}
		thCount := thCountByAgent[ar.ID]

		sctx := pulseSessionContext{
			now:            now,
			isOwned:        isOwned,
			agentType:      ar.AgentType,
			machineID:      ar.MachineID,
			thCount:        thCount,
			hasOutage:      hasOutage,
			discoObj:       discoObj,
			presences:      presences,
			sessSpaces:     sessSpaces,
			declaredModels: declaredModels,
			deliveryStates: deliveryStates,
			activities:     activities,
		}
		sessList := make([]pulseSessionJSON, 0, len(psList))
		sessStates := make([]domain.SessionState, 0, len(psList))
		for _, pr := range psList {
			sessJSON, liveState := buildPulseSessionJSON(pr, sctx)
			built.liveStates[pr.SessionID] = liveState
			built.keptSessions[pr.SessionID] = true
			sessStates = append(sessStates, liveState)
			if isOwned && (liveState == "listening" || liveState == "busy") {
				byMachine[ar.Machine].Listening++
			}
			sessList = append(sessList, sessJSON)
		}

		items = append(items, buildPulseAgentItem(ar, isOwned, thCount, endedCountByAgent[ar.ID], sessList, sessStates))
	}
	return items, byMachine, machOrder, built
}
func (h *Handler) countPulseAgentThreads(ctx context.Context, userID int64, contextMode string, snap sessionapp.PulseSnapshot) map[int64]int {
	counts := make(map[int64]int, len(snap.Agents))
	if len(snap.ThreadPairs) == 0 {
		return counts
	}
	// The Work / Personal filter: only the threads of the visible context count.
	var tctx map[int64]httpx.ThreadContext
	if contextMode != domain.SpaceKeyAll {
		tctx = h.reads().LoadThreadContexts(ctx, userID, snap.ThreadIDs)
	}
	for _, pr := range snap.ThreadPairs {
		if tctx == nil || domain.SpaceSetVisible(tctx[pr.ThreadID].Spaces, contextMode) {
			counts[pr.AgentID]++
		}
	}
	return counts
}

// countPulseEndedSessions counts each agent's ended sessions of the visible context; a
// failed space read hides them under a filter and is named in unread.
func (h *Handler) countPulseEndedSessions(ctx context.Context, userID int64, contextMode string, snap sessionapp.PulseSnapshot, unread *sessionapp.UnreadParts) map[int64]int {
	counts := make(map[int64]int, len(snap.Agents))
	if len(snap.EndedPairs) == 0 {
		return counts
	}
	// The Work / Personal filter: only the ended sessions of the visible context count.
	var sspaces map[int64]domain.SpaceSet
	if contextMode != domain.SpaceKeyAll {
		spaces, endedUnread := h.deps.LoadSessionSpaces(ctx, userID, snap.EndedSessionIDs)
		sspaces = spaces
		unread.Add(endedUnread...)
	}
	for _, pr := range snap.EndedPairs {
		if sspaces == nil || domain.SpaceSetVisible(sspaces[pr.SessionID], contextMode) {
			counts[pr.AgentID]++
		}
	}
	return counts
}

func matchesPulseFilters(ar sessionports.PulseAgentRow, isOwned bool, machineFilter, agentFilter string) bool {
	if machineFilter != "" {
		if !isOwned || !strings.EqualFold(ar.Machine, machineFilter) {
			return false
		}
	}
	if agentFilter != "" {
		matched := strings.EqualFold(ar.Name, agentFilter) ||
			(isOwned && strings.EqualFold(ar.Handle, agentFilter))
		if !matched {
			return false
		}
	}
	return true
}

func filterPulseOpenSessions(
	psList []sessionports.PulseOpenSessionRow,
	contextMode string,
	isOwned bool,
	sessSpaces map[int64]domain.SpaceSet,
	foreignVisible map[int64]bool,
) ([]sessionports.PulseOpenSessionRow, bool) {
	if contextMode == domain.SpaceKeyAll || len(psList) == 0 {
		return psList, true
	}
	kept := psList[:0:0]
	for _, pr := range psList {
		if isOwned && domain.SpaceSetVisible(sessSpaces[pr.SessionID], contextMode) ||
			!isOwned && foreignVisible[pr.SessionID] {
			kept = append(kept, pr)
		}
	}
	// An agent left with none of its sessions goes, and counts nowhere.
	if len(kept) == 0 {
		return nil, false
	}
	return kept, true
}

func recordPulseMachineAgent(byMachine map[string]*pulseMachineJSON, machOrder []string, ar sessionports.PulseAgentRow) []string {
	if _, ok := byMachine[ar.Machine]; !ok {
		machOrder = append(machOrder, ar.Machine)
		byMachine[ar.Machine] = &pulseMachineJSON{
			Machine:   ar.Machine,
			Kind:      domain.MachineKind(ar.MachineKind),
			Agents:    []string{},
			Listening: 0,
		}
	}
	byMachine[ar.Machine].Agents = append(byMachine[ar.Machine].Agents, ar.Handle)
	return machOrder
}

type pulsePresenceFields struct {
	lastPulseAt *time.Time
	pulseState  *domain.PulseState
	presVal     *domain.PresenceState
	presNote    *string
	presAt      *time.Time
	inTurn      *bool
}

func extractPulsePresence(presPtr *ports.SessionPresence, isOwned bool) pulsePresenceFields {
	if presPtr == nil {
		return pulsePresenceFields{}
	}
	f := pulsePresenceFields{lastPulseAt: presPtr.LastPulseAt, presAt: presPtr.PresenceAt, inTurn: presPtr.InTurn}
	if presPtr.PulseState != "" {
		ps := domain.PulseState(presPtr.PulseState)
		f.pulseState = &ps
	}
	if presPtr.Presence != "" {
		pv := domain.PresenceState(presPtr.Presence)
		f.presVal = &pv
	}
	if isOwned && presPtr.PresenceNote != "" {
		pn := presPtr.PresenceNote
		f.presNote = &pn
	}
	return f
}

func buildPulseSessionJSON(pr sessionports.PulseOpenSessionRow, sctx pulseSessionContext) (pulseSessionJSON, domain.SessionState) {
	var (
		liveState    domain.SessionState
		hasDeliverer bool
		effMode      domain.EffectiveWakeMode
		wakeupMode   domain.EffectiveWakeMode
		wakeupSource string
		wakeupReason string
		pf           pulsePresenceFields
	)
	var presPtr *ports.SessionPresence
	if p, ok := sctx.presences[pr.SessionID]; ok {
		cp := p
		presPtr = &cp
	}
	subscription := sctx.deliveryStates[pr.SessionID]
	answer := httpx.SessionAnswer(sctx.now, httpx.SessionLiveStateInput{
		Deliverer: pr.Deliverer, HeartbeatAt: pr.HeartbeatAt, LastSeenAt: &pr.LastSeenAt,
		Presence: presPtr, HasDisconnection: sctx.hasOutage, DeliveryBlocked: httpx.DerefStrPtr(pr.DeliveryBlocked),
		Hibernated: pr.Hibernated, Suspended: subscription.Suspended,
		CreditPaused: subscription.CreditPaused, CreditPausedUntil: subscription.CreditPausedUntil,
	})
	liveState = answer.State
	if pr.Hibernated {
		hasDeliverer = true
		effMode = domain.EffectiveWakeModeOnMessage
		wakeupMode = domain.EffectiveWakeModeOnMessage
		wakeupSource = "handoff"
		wakeupReason = "hibernated — wakes on a human message, a request, a reply or a mention, or an invite"
	} else {
		hasDeliverer = pr.Deliverer != nil && *pr.Deliverer == "connector"
		effMode, wakeupReason = domain.EffectiveWakeModePoll, "no active push deliverer"
		if hasDeliverer && pr.WakeMode == domain.WakeModePush {
			effMode, wakeupReason = domain.EffectiveWakeModePush, "delivered by connector"
		}
		wakeupMode = domain.EffectiveWakeMode(pr.WakeMode)
		wakeupSource = "declaration"
		pf = extractPulsePresence(presPtr, sctx.isOwned)
	}
	sessKeyVal, pidVal, cwdVal := "", (*int)(nil), (*string)(nil)
	var metricsVal *httpx.SessionMetricsView
	var delivererVal *string
	var delivBlockedVal *pulseDeliveryBlockedJSON
	if sctx.isOwned {
		sessKeyVal, pidVal, cwdVal = pr.SessionKey, pr.PID, pr.CWD
		if !pr.Hibernated {
			delivBlockedVal = deliveryBlockedToJSON(pr.DeliveryBlocked, pr.DeliveryBlockedAt)
			delivererVal = pr.Deliverer
		}
		mv := httpx.BuildSessionMetricsView(sctx.now, httpx.SessionMetricsInput{
			Model: pr.Model, AgentType: sctx.agentType, ContextUsed: pr.ContextUsed, ContextMax: pr.ContextMax,
			Nature: pr.MetricNature, State: pr.MetricState, Reason: pr.MetricReason,
			MeasuredAt: pr.MetricMeasuredAt, MeasuredFor: pr.MetricMeasuredFor, InTurn: pf.inTurn,
			LastSeenAt: &pr.LastSeenAt, DeclaredModels: httpx.LookupDeclaredModelsForSession(sctx.declaredModels, sctx.machineID, sctx.agentType),
		})
		metricsVal = &mv
	}
	out := pulseSessionJSON{
		SessionID:       pr.SessionID,
		Code:            pr.Code,
		Role:            httpx.NullableStrPtr(pr.Role),
		State:           liveState,
		InTurn:          pf.inTurn,
		WakeMode:        pr.WakeMode,
		EffectiveMode:   effMode,
		Wakeup:          pulseWakeupJSON{Mode: wakeupMode, Source: wakeupSource, Yes: hasDeliverer, Reason: wakeupReason},
		Adapter:         pr.Adapter,
		SessionKey:      sessKeyVal,
		StartedAt:       pr.StartedAt.UTC().Format(time.RFC3339Nano),
		LastSeenAt:      pr.LastSeenAt.UTC().Format(time.RFC3339Nano),
		LastPulseAt:     httpx.NullableTimeStr(pf.lastPulseAt),
		PulseState:      pf.pulseState,
		WaitingUntil:    nil,
		Deliverer:       delivererVal,
		LastReadAt:      nil,
		ThreadsListened: sctx.thCount,
		RelaunchOf:      nil,
		RelaunchState:   domain.RelaunchStateNone,
		RelaunchOfCode:  nil,
		PID:             pidVal,
		CWD:             cwdVal,
		Presence:        pf.presVal,
		PresenceNote:    pf.presNote,
		PresenceAt:      httpx.NullableTimeStr(pf.presAt),
		Metrics:         metricsVal,
		End:             nil,
		Disconnection:   sctx.discoObj,
		DeliveryBlocked: delivBlockedVal,
		Answer:          pulseAnswerFrom(answer),
		Spaces:          httpx.NonNilStrings(sctx.sessSpaces[pr.SessionID].Keys),
		AllSpaces:       sctx.sessSpaces[pr.SessionID].AllSpaces,
		Activity:        sctx.activities[pr.SessionID],
	}
	handoffState := pr.HandoffState
	if pr.Hibernated && handoffState == "" {
		handoffState = "hibernated"
	}
	out.Handoff = domain.PulseHandoffOf(domain.HandoffState(handoffState))
	out.HandingOver = domain.IsSessionHandingOver(false, domain.HandoffState(handoffState))
	if pr.Hibernated {
		hibernated := true
		out.Hibernated = &hibernated
	}
	applyPulseOwnedQuadruplet(&out, sctx.isOwned, "", pr.ToolAccountID, pr.AccountProvider, pr.AccountLabel, pr.Model)
	return out, liveState
}
func buildPulseAgentItem(ar sessionports.PulseAgentRow, isOwned bool, thCount, endedCount int, sessList []pulseSessionJSON, sessStates []domain.SessionState) pulseAgentItemJSON {
	handleVal := ar.Handle
	machVal := ar.Machine
	repoVal := ar.Repo
	if !isOwned {
		handleVal = ar.Name
		machVal = ""
		repoVal = ""
	}
	return pulseAgentItemJSON{
		Handle:          handleVal,
		Name:            ar.Name,
		Machine:         machVal,
		AgentType:       ar.AgentType,
		Repo:            repoVal,
		CreatedAt:       ar.CreatedAt.UTC().Format(time.RFC3339Nano),
		LastSeenAt:      ar.LastSeenAt.UTC().Format(time.RFC3339Nano),
		State:           rankPulseAgentState(sessStates),
		ThreadsListened: thCount,
		Sessions:        sessList,
		SessionsEnded:   endedCount,
	}
}
