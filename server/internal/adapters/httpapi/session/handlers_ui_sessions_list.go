package session

import (
	"context"
	"fmt"
	"net/http"
	sessionports "odea/server/internal/ports/session"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

type uiSessionBuildContext struct {
	now             time.Time
	snap            sessionapp.UISessionsSnapshot
	declaredModels  map[httpx.MachineToolKey][]httpx.DeclaredModelWindow
	sessionSpaces   map[int64]domain.SpaceSet
	presences       map[int64]ports.SessionPresence
	requestedLevels map[int64]string
	levelChoices    []domain.LevelModelChoice
	levelOverrides  []domain.UserLevelOverride
	// One grouped read for the whole list (#895).
	deliveryStates map[int64]domain.DeliverySessionState
}

// supportsHotEffort reports whether a live session can change its reasoning
// effort, as its connector declared for the machine, or for the session, which wins.
func supportsHotEffort(installationCaps, sessionCaps []byte) bool {
	const key = "odea/session.effort.set"
	hot := false
	for _, raw := range [][]byte{installationCaps, sessionCaps} {
		present, missing := httpx.ExtractDeclarationMaps(raw)
		if _, ok := present[key]; ok {
			hot = true
		}
		if _, ok := missing[key]; ok {
			hot = false
		}
	}
	return hot
}

func (h *Handler) handleUIListSessionsParity(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))
	r = r.WithContext(ctx)

	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	contextMode, err := h.reads().ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	sessionsOut := make([]uiSessionItem, 0)
	openCount := 0
	endedCount := 0
	anyOpen := false
	var unread []apiv3.UnreadPart
	var takeovers []domain.SessionTakeover
	var shades map[string]int

	if h.deps.DBReady && h.deps.Sessions != nil {
		snap, err := h.deps.Sessions.GetUISessionsSnapshot(r.Context(), actor.UserID)
		timer.Mark("snapshot")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("list ui sessions: %w", err))
			return
		}
		readUnread := sessionapp.NewUnreadParts(h.deps.Logger)
		sessionsOut, openCount, endedCount, anyOpen = h.assembleUISessions(r.Context(), actor.UserID, contextMode, now, snap, readUnread)
		unread = append(snap.Unread, readUnread.List()...)
		takeovers, shades = snap.Takeovers, snap.Shades
		timer.Mark("assemble")
	}

	var autoHandoff *httpx.AutoHandoffSettingsResponse
	if h.deps.BuildAutoHandoffPayload != nil {
		autoHandoff, _ = h.deps.BuildAutoHandoffPayload(r.Context(), actor.UserID) // best effort: the field is omitted rather than sent as a default
	}
	timer.Mark("auto_handoff")
	httpx.WriteJSON(w, http.StatusOK, uiSessionsListResponse{
		Sessions:       sessionsOut,
		Open:           openCount,
		Ended:          endedCount,
		EndedSinceDays: 7,
		Active:         anyOpen, // any open session, whatever the filter
		AutoHandoff:    autoHandoff,
		Unread:         unread,
		Takeovers:      httpx.TakeoversByCode(takeovers),
		Shades:         shades,
	})
	timer.Mark("write_json")
}

func (h *Handler) assembleUISessions(ctx context.Context, userID int64, contextMode string, now time.Time, snap sessionapp.UISessionsSnapshot, unread *sessionapp.UnreadParts) ([]uiSessionItem, int, int, bool) {
	var presences map[int64]ports.SessionPresence
	if h.deps.HasOrchestration {
		presences = httpx.GetSessionPresences(ctx, h.deps.Ephemeral, snap.SessionIDs)
	}
	bCtx := uiSessionBuildContext{
		now:             now,
		snap:            snap,
		declaredModels:  declaredModelsFromInstallations(snap.Installations),
		sessionSpaces:   h.uiSessionSpacesFromSnapshot(ctx, userID, snap.Sessions, unread),
		presences:       presences,
		requestedLevels: snap.RequestedLevels,
		levelChoices:    h.reads().LoadUserLevelModelChoicesByOwners(ctx, []int64{userID})[userID],
		levelOverrides:  h.reads().LoadUserLevelOverridesByOwners(ctx, []int64{userID})[userID],
		deliveryStates:  h.loadUISessionsDeliveryStates(ctx, userID, snap),
	}
	sessionsOut := make([]uiSessionItem, 0, len(snap.Sessions))
	openCount := 0
	endedCount := 0
	anyOpen := false
	for _, sr := range snap.Sessions {
		if sr.EndedAt == nil {
			anyOpen = true
		}
		// Space filter: sessions outside the selected space are absent.
		if !domain.SpaceSetVisible(bCtx.sessionSpaces[sr.ID], contextMode) {
			continue
		}
		if sr.EndedAt == nil {
			openCount++
		} else {
			endedCount++
		}
		sessionsOut = append(sessionsOut, buildUISessionItem(bCtx, sr))
	}
	return sessionsOut, openCount, endedCount, anyOpen
}

func (h *Handler) uiSessionSpacesFromSnapshot(ctx context.Context, userID int64, rows []sessionports.UISessionListRow, unread *sessionapp.UnreadParts) map[int64]domain.SpaceSet {
	if h.deps.LoadProjectIndex == nil || userID <= 0 || len(rows) == 0 {
		return make(map[int64]domain.SpaceSet)
	}
	idx, err := h.deps.LoadProjectIndex(ctx, userID)
	if !unread.Read(ctx, apiv3.UnreadPartProjectIndex, err) {
		// an unreadable project index hides these sessions under a space filter
		ids := make([]int64, 0, len(rows))
		for _, sr := range rows {
			ids = append(ids, sr.ID)
		}
		return httpx.UnreadableSpaces(ids)
	}
	projRows := make([]httpx.SessionProjectRow, 0, len(rows))
	for _, sr := range rows {
		projRows = append(projRows, httpx.SessionProjectRow{
			SessionID:    sr.ID,
			MachineOwner: userID,
			Input: domain.SessionProjectInput{
				RepositoryID: sr.RepositoryID,
				Remote:       sr.RepoRemote,
				RepoRoot:     sr.RepoRoot,
				CWD:          sr.CWD,
				AgentRepo:    sr.AgentRepo,
				MachineID:    sr.MachineID,
			},
		})
	}
	return httpx.ResolveSessionSpacesFromRows(userID, idx, projRows)
}

func (h *Handler) loadUISessionsDeliveryStates(ctx context.Context, userID int64, snap sessionapp.UISessionsSnapshot) map[int64]domain.DeliverySessionState {
	if !h.deps.HasOrchestration || h.deps.GetOwnerCreditAndSuspensionStates == nil || userID <= 0 || len(snap.Sessions) == 0 {
		return nil
	}
	installations := make([]domain.Installation, 0, len(snap.Installations))
	for _, inst := range snap.Installations {
		installations = append(installations, domain.Installation{
			ID: inst.ID, MachineID: inst.MachineID, Tool: inst.Tool, Capabilities: inst.Capabilities,
			ParallelAccounts: inst.ParallelAccounts, ToolAccountID: inst.ToolAccountID, Accounts: inst.Accounts,
		})
	}
	inputs := make([]DeliverySessionCreditInput, 0, len(snap.Sessions))
	for _, sr := range snap.Sessions {
		inputs = append(inputs, DeliverySessionCreditInput{
			SessionID:      sr.ID,
			MachineID:      sr.MachineID,
			Adapter:        sr.Adapter,
			AgentType:      sr.AgentType,
			Model:          httpx.DerefStrPtr(sr.Model),
			ToolAccountID:  sr.ToolAccountID,
			InstallationID: sr.InstallationID,
		})
	}
	states, err := h.deps.GetOwnerCreditAndSuspensionStates(ctx, userID, inputs, installations)
	if err != nil {
		return nil
	}
	return states
}

func buildUISessionItem(bCtx uiSessionBuildContext, sr sessionports.UISessionListRow) uiSessionItem {
	openThreads, closedThreads := buildUISessionThreads(bCtx.snap.PartsByAgent[sr.AgentID], sr.ID)
	lastActAt, lastActSrc := buildUISessionLastActivity(sr, bCtx.snap.LastMsgBySession)
	dName := sr.Role
	if dName == "" {
		dName = sr.Code
	}
	var presPtr *ports.SessionPresence
	if p, ok := bCtx.presences[sr.ID]; ok {
		cp := p
		presPtr = &cp
	}
	subscription := bCtx.deliveryStates[sr.ID]
	answer := httpx.SessionAnswer(bCtx.now, httpx.SessionLiveStateInput{
		EndedAt:         sr.EndedAt,
		Deliverer:       sr.Deliverer,
		HeartbeatAt:     sr.HeartbeatAt,
		LastSeenAt:      &sr.LastSeenAt,
		Presence:        presPtr,
		DeliveryBlocked: httpx.DerefStrPtr(sr.DelivBlocked),
		Hibernated:      sr.HandoffState != nil && *sr.HandoffState == "hibernated",
		Suspended:       subscription.Suspended,
		CreditPaused:    subscription.CreditPaused, CreditPausedUntil: subscription.CreditPausedUntil,
	})
	liveState := answer.State
	if liveState == "working" {
		liveState = "busy"
	}
	var effort *uiSessionEffort
	var effortLevel string
	if sr.Reasoning != nil && strings.TrimSpace(*sr.Reasoning) != "" {
		effortLevel = strings.TrimSpace(*sr.Reasoning)
		effort = &uiSessionEffort{
			Level:  effortLevel,
			Source: "requested",
		}
	}
	inTurn, lastPulseAt, presVal, presNote, presAt := buildUISessionPresenceFields(presPtr)
	isSpawned := bCtx.snap.SpawnedByAgora[sr.ID]
	reqEffortVal, reqEndVal, compReqVal, takeoverVal := buildUISessionOptionalRefs(bCtx.snap, sr.ID)

	var levelPtr *domain.CognitiveLevel
	if lv := httpx.ResolvedSessionLevelPtr(sr.AgentType, sr.Model, effortLevel, bCtx.levelChoices, bCtx.levelOverrides); lv != nil {
		l := domain.CognitiveLevel(*lv)
		levelPtr = &l
	}

	return uiSessionItem{
		Usage:           buildUISessionUsage(sr),
		ID:              sr.ID,
		Code:            sr.Code,
		Role:            usageStrPtr(sr.Role),
		DisplayName:     dName,
		Agent:           sr.Agent,
		Handle:          sr.Handle,
		Machine:         sr.Machine,
		AgentType:       sr.AgentType,
		Repo:            sr.Repo,
		Spaces:          httpx.NonNilStrings(bCtx.sessionSpaces[sr.ID].Keys),
		AllSpaces:       bCtx.sessionSpaces[sr.ID].AllSpaces,
		HasFolder:       strings.TrimSpace(sr.CWD) != "",
		Tool:            sr.AgentType,
		ToolAccountID:   sr.ToolAccountID,
		Provider:        usageStrPtr(sr.AccountProvider),
		AccountLabel:    usageStrPtr(sr.AccountLabel),
		BillingTier:     httpx.SessionBillingTierPtr(sr.BillingTier),
		Model:           sr.Model,
		Effort:          effort,
		Level:           levelPtr,
		RequestedLevel:  usageStrPtr(bCtx.requestedLevels[sr.ID]),
		HotEffort:       supportsHotEffort(sr.InstCaps, sr.Caps),
		RequestedEffort: reqEffortVal,
		Origin:          uiSessionOrigin{Agora: isSpawned},
		Threads: uiSessionThreads{
			Open:   openThreads,
			Closed: closedThreads,
		},
		NoOpenThread: len(openThreads) == 0,
		LastActivity: uiSessionLastActivity{
			At:     lastActAt.UTC().Format(time.RFC3339Nano),
			Source: lastActSrc,
		},
		LastSeenAt:      sr.LastSeenAt.UTC().Format(time.RFC3339Nano),
		LastPulseAt:     usageTimeStrPtr(lastPulseAt),
		State:           liveState,
		Answer:          uiSessionAnswerFrom(answer),
		DeliveryBlocked: sr.DelivBlocked,
		StartedAt:       sr.StartedAt.UTC().Format(time.RFC3339Nano),
		EndedAt:         usageTimeStrPtr(sr.EndedAt),
		EndReason:       uiSessionEndReasonPtr(sr.EndReason),
		End:             buildUISessionEndPolicy(sr, isSpawned, sr.Deliverer),
		RequestedEnd:    reqEndVal,
		Metrics: httpx.PtrOf(httpx.BuildSessionMetricsView(bCtx.now, httpx.SessionMetricsInput{
			Model:          sr.Model,
			AgentType:      sr.AgentType,
			ContextUsed:    sr.CtxUsed,
			ContextMax:     sr.CtxMax,
			Nature:         sr.MNature,
			State:          sr.MState,
			Reason:         sr.MReason,
			MeasuredAt:     sr.MMeasuredAt,
			MeasuredFor:    sr.MMeasuredFor,
			EndedAt:        sr.EndedAt,
			InTurn:         inTurn,
			LastSeenAt:     &sr.LastSeenAt,
			DeclaredModels: httpx.LookupDeclaredModelsForSession(bCtx.declaredModels, sr.MachineID, sr.AgentType),
		})),
		CompactionRequested: compReqVal,
		Presence:            presVal,
		PresenceNote:        presNote,
		PresenceAt:          usageTimeStrPtr(presAt),
		Handoff:             buildUISessionHandoff(sr),
		HandingOver:         sr.HandoffID != nil && sr.HandoffState != nil && domain.IsSessionHandingOver(sr.EndedAt != nil, domain.HandoffState(*sr.HandoffState)),
		TakeoverOf:          takeoverVal,
		IdentityProof:       domain.SessionIdentityProofOf(sr.SecretBound),
	}
}

// uiSessionEndReasonPtr converts a nullable end_reason column string into
// the typed *apiv3.SessionEndReason wire field.
func uiSessionEndReasonPtr(raw *string) *apiv3.SessionEndReason {
	if raw == nil || *raw == "" {
		return nil
	}
	r := apiv3.SessionEndReason(*raw)
	return &r
}

// uiSessionUsage is the typed view of a session's cumulative token counters. "tokens"
// sums the four counters; absent counters stay null. A nil value means nothing is measured,
// so the context gauge ("metrics") keeps its own, separate meaning.
type uiSessionUsage struct {
	Input             *int64             `json:"input"`
	Output            *int64             `json:"output"`
	CacheRead         *int64             `json:"cache_read"`
	CacheWrite        *int64             `json:"cache_write"`
	CacheWriteMeasure apiv3.MeasureState `json:"cache_write_measure"`
	Tokens            int64              `json:"tokens"`
	Requests          *int               `json:"requests"`
	RequestsMeasure   apiv3.MeasureState `json:"requests_measure"`
	EstimatedCostUSD  *float64           `json:"estimated_cost_usd"`
}

// buildUISessionUsage exposes the cumulative token counters of a session when at least
// one is measured; nil otherwise.
func buildUISessionUsage(sr sessionports.UISessionListRow) *uiSessionUsage {
	if sr.TokensInput == nil && sr.TokensOutput == nil && sr.TokensCacheRead == nil &&
		sr.TokensCacheWrite == nil && sr.TokensCacheWrite5m == nil && sr.TokensCacheWrite1h == nil &&
		sr.TokensRequests == nil {
		return nil
	}
	var tokens int64
	for _, v := range []*int64{sr.TokensInput, sr.TokensOutput, sr.TokensCacheRead, sr.TokensCacheWrite} {
		if v != nil {
			tokens += *v
		}
	}
	hasTokenUsage := sr.TokensInput != nil || sr.TokensOutput != nil || sr.TokensCacheRead != nil ||
		sr.TokensCacheWrite != nil || sr.TokensCacheWrite5m != nil || sr.TokensCacheWrite1h != nil
	costUSD := domain.ComputeSessionCostUSD(domain.SessionCostInput{
		Tool:         resolvedUsageTool(sr.AgentType, sr.Adapter),
		Provider:     domain.ResolveUsageSessionProvider(sr.AccountProvider, sr.AgentType, sr.Adapter),
		Model:        httpx.DerefStrPtr(sr.Model),
		BillingTier:  apiv3.BillingTier(sr.BillingTier),
		HasUsage:     hasTokenUsage,
		Input:        httpx.DerefInt64Ptr(sr.TokensInput),
		Output:       httpx.DerefInt64Ptr(sr.TokensOutput),
		CacheRead:    httpx.DerefInt64Ptr(sr.TokensCacheRead),
		CacheWrite:   httpx.DerefInt64Ptr(sr.TokensCacheWrite),
		CacheWrite5m: sr.TokensCacheWrite5m,
		CacheWrite1h: sr.TokensCacheWrite1h,
	})
	return &uiSessionUsage{
		Input:             sr.TokensInput,
		Output:            sr.TokensOutput,
		CacheRead:         sr.TokensCacheRead,
		CacheWrite:        sr.TokensCacheWrite,
		CacheWriteMeasure: apiv3.MeasureStateOf(sr.TokensCacheWrite != nil),
		Tokens:            tokens,
		Requests:          sr.TokensRequests,
		RequestsMeasure:   apiv3.MeasureStateOf(sr.TokensRequests != nil),
		EstimatedCostUSD:  costUSD,
	}
}

func buildUISessionThreads(parts []sessionports.AgentThreadParticipationRow, sessionID int64) ([]uiSessionThreadRef, []uiSessionThreadRef) {
	openThreads := make([]uiSessionThreadRef, 0)
	closedThreads := make([]uiSessionThreadRef, 0)
	seenOpen := make(map[int64]struct{})
	seenClosed := make(map[int64]struct{})
	for _, pr := range parts {
		if pr.SessionID != nil && *pr.SessionID != sessionID {
			continue
		}
		entry := uiSessionThreadRef{
			ID:            pr.ThreadID,
			Subject:       pr.Subject,
			Participating: true,
			BySession:     pr.SessionID != nil,
			State:         domain.ThreadState(pr.State),
		}
		if pr.State == "open" {
			if _, dup := seenOpen[pr.ThreadID]; !dup {
				seenOpen[pr.ThreadID] = struct{}{}
				entry.State = ""
				openThreads = append(openThreads, entry)
			}
			continue
		}
		if _, dup := seenClosed[pr.ThreadID]; !dup {
			seenClosed[pr.ThreadID] = struct{}{}
			closedThreads = append(closedThreads, entry)
		}
	}
	return openThreads, closedThreads
}

func buildUISessionLastActivity(sr sessionports.UISessionListRow, lastMsgs map[int64]time.Time) (time.Time, string) {
	lastActAt := sr.LastSeenAt
	lastActSrc := "seen"
	if lastMsgAt, ok := lastMsgs[sr.ID]; ok && lastMsgAt.After(lastActAt) {
		return lastMsgAt, "message"
	}
	if _, ok := lastMsgs[sr.ID]; !ok && !sr.LastSeenAt.After(sr.StartedAt) {
		lastActSrc = "start"
	}
	return lastActAt, lastActSrc
}

func buildUISessionHandoff(sr sessionports.UISessionListRow) *uiSessionHandoff {
	if sr.HandoffID == nil || sr.HandoffState == nil {
		return nil
	}
	return &uiSessionHandoff{
		ID:      *sr.HandoffID,
		State:   domain.HandoffState(*sr.HandoffState),
		HasNote: sr.HandoffHasNote != nil && *sr.HandoffHasNote,
		Trigger: domain.HandoffTrigger(httpx.DerefStrPtr(sr.HandoffTrigger)),
		Reason:  httpx.DerefStrPtr(sr.HandoffReason),
	}
}

// buildUISessionEndPolicy says what ending would do, and whether it can be done at
// all: a session that is only asleep can be ended (the sleep is cancelled and
// nothing runs on a host), a session that has really finished cannot.
func buildUISessionEndPolicy(sr sessionports.UISessionListRow, isSpawned bool, deliverer *string) uiSessionEndPolicy {
	hibernated := sr.HandoffState != nil && *sr.HandoffState == "hibernated"
	if !domain.SessionEndable(sr.EndedAt, hibernated) {
		return uiSessionEndPolicy{
			Mode:       domain.SessionEndMode("none"),
			ReasonCode: "session_ended",
		}
	}
	if hibernated {
		return uiSessionEndPolicy{
			Mode:       domain.SessionEndMode("odea_only"),
			ReasonCode: "session_asleep",
		}
	}
	if isSpawned {
		return uiSessionEndPolicy{
			Mode:       domain.SessionEndMode("process"),
			Via:        "launch",
			ReasonCode: "session_spawned",
		}
	}
	if deliverer != nil && strings.TrimSpace(*deliverer) != "" {
		return uiSessionEndPolicy{
			Mode:       domain.SessionEndMode("odea_only"),
			ReasonCode: "process_external",
		}
	}
	return uiSessionEndPolicy{
		Mode:       "odea_only",
		ReasonCode: "process_not_wakeable",
	}
}

func buildUISessionActionRef(ref sessionapp.UISessionsActionRef, includeLevel bool) *uiSessionActionRef {
	out := &uiSessionActionRef{
		ID:          ref.ID,
		State:       domain.ActionState(ref.State),
		RequestedAt: ref.RequestedAt.UTC().Format(time.RFC3339Nano),
	}
	if includeLevel && ref.Level != "" {
		out.Level = domain.EffortLevel(ref.Level)
	}
	return out
}

func buildUISessionOptionalRefs(snap sessionapp.UISessionsSnapshot, sessionID int64) (*uiSessionActionRef, *uiSessionActionRef, *uiSessionActionRef, *uiSessionTakeoverOf) {
	var reqEffortVal, reqEndVal, compReqVal *uiSessionActionRef
	var takeoverVal *uiSessionTakeoverOf
	if v, ok := snap.RequestedEffortBySess[sessionID]; ok {
		reqEffortVal = buildUISessionActionRef(v, true)
	}
	if v, ok := snap.RequestedEndBySess[sessionID]; ok {
		reqEndVal = buildUISessionActionRef(v, false)
	}
	if v, ok := snap.CompactionBySess[sessionID]; ok {
		compReqVal = buildUISessionActionRef(v, false)
	}
	if v, ok := snap.TakeoverOfBySess[sessionID]; ok {
		takeoverVal = &uiSessionTakeoverOf{
			ID:   v.ID,
			Code: v.Code,
			Name: v.Name,
		}
	}
	return reqEffortVal, reqEndVal, compReqVal, takeoverVal
}

func declaredModelsFromInstallations(rows []sessionports.UIInstallationRow) map[httpx.MachineToolKey][]httpx.DeclaredModelWindow {
	out := make(map[httpx.MachineToolKey][]httpx.DeclaredModelWindow)
	for _, row := range rows {
		var parsed []httpx.DeclaredModelWindow
		for _, ia := range row.Accounts {
			parsed = append(parsed, httpx.ParseDeclaredModelsJSON(ia.Models)...)
		}
		if len(parsed) == 0 {
			parsed = httpx.ParseInstallationModelsFromCaps(row.Capabilities)
		}
		if len(parsed) > 0 {
			out[httpx.MachineToolKey{MachineID: row.MachineID, Tool: row.Tool}] = parsed
		}
	}
	return out
}
