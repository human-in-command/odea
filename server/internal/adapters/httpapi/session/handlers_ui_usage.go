package session

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

const maxUsageGroups = 12

type usageAgg struct {
	sessions    int
	tokens      int64
	requests    int64
	reqReported bool
}

type usageAccumulation struct {
	sessionsOut []uiUsageSessionItem
	engines     map[string]int64
	repoAgg     map[string]*usageAgg
	threadAgg   map[int64]*usageAgg
	launcherAgg map[string]*usageAgg
	modelInputs []domain.UsageSessionModelInput
	openCount   int
	sumTokens   int64
	sumIn       int64
	sumOut      int64
	sumCR       int64
	sumCW       int64
	cwReported  bool
	sumReq      int64
	reqReported bool
}

func (h *Handler) handleUIUsageParity(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))
	r = r.WithContext(ctx)
	defer func() { timer.LogRouteIfSlow(h.deps.Logger, "GET /api/v3/ui/usage", httpx.UiUsageSlowThreshold) }()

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
	win, customRange, filters, err := h.parseUsageQueryFilters(r, now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	includeSubscriptions, err := parseIncludeSubscriptionsParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	view := h.computeUsageView(r.Context(), actor, contextMode, win, filters, now, usageViewOptions{
		IncludeSubscriptions: actor.Kind != domain.ActorSession && includeSubscriptions,
		IncludeCacheMinutes:  true,
		IncludeMessageCounts: false,
		IncludeLineage:       false,
	}, timer)

	acc := usageAccumulation{
		sessionsOut: make([]uiUsageSessionItem, 0, len(view.screen.Sessions)),
		engines:     make(map[string]int64),
		repoAgg:     make(map[string]*usageAgg),
		threadAgg:   make(map[int64]*usageAgg),
		launcherAgg: make(map[string]*usageAgg),
		modelInputs: make([]domain.UsageSessionModelInput, 0, len(view.screen.Sessions)),
	}
	quotaDeltas := make(map[string]domain.AccountQuotaDelta)
	toolCacheInputs := make([]domain.ToolCacheEfficiencyInput, 0)

	if len(view.screen.Sessions) > 0 {
		activeRaw := make([]sessionports.UsageSessionRow, 0, len(view.screen.Sessions))
		for _, s := range view.screen.Sessions {
			activeRaw = append(activeRaw, view.rawList[s.SourceIndex])
		}
		quotaShares, byProv := computeUsageQuotaShares(activeRaw, view.snap, view.levelChoices, view.levelOverrides)
		quotaDeltas = byProv
		accumulateUsageSessions(activeRaw, view.snap, view.sessionSpaces, view.levelChoices, view.levelOverrides, quotaShares, &acc, filters.Since, filters.Until, &toolCacheInputs)
		measuresByID := make(map[int64]apiv3.UsageMeasureTotals, len(view.screen.Sessions))
		for _, s := range view.screen.Sessions {
			measuresByID[s.Item.ID] = s.Item.Measures
		}
		for i := range acc.sessionsOut {
			if m, ok := measuresByID[acc.sessionsOut[i].ID]; ok {
				acc.sessionsOut[i].Measures = &m
			}
		}
	}

	filterOut := view.screen.Filter
	filterOptionsOut := view.screen.FilterOptions
	rhythmOut := view.screen.Rhythm
	compareOut := view.screen.Compare

	httpx.WriteJSON(w, http.StatusOK, uiUsageResponse{
		Totals: uiUsageTotals{
			Sessions:          len(acc.sessionsOut),
			Open:              acc.openCount,
			Tokens:            acc.sumTokens,
			Requests:          acc.sumReq,
			RequestsMeasure:   apiv3.MeasureStateOf(acc.reqReported),
			Engines:           acc.engines,
			Input:             acc.sumIn,
			Output:            acc.sumOut,
			CacheRead:         acc.sumCR,
			CacheWrite:        acc.sumCW,
			CacheWriteMeasure: apiv3.MeasureStateOf(acc.cwReported),
		},
		Sessions:        acc.sessionsOut,
		Repositories:    buildUsageNamedGroups(acc.repoAgg, view.snap.RepoSlots, true, maxUsageGroups),
		Threads:         buildUsageThreadGroups(acc.threadAgg, view.snap.ThreadSubjects, maxUsageGroups),
		Models:          buildUsageModelGroups(acc.modelInputs, maxUsageGroups),
		Launchers:       buildUsageNamedGroups(acc.launcherAgg, nil, false, maxUsageGroups),
		QuotaDeltas:     quotaDeltas,
		Now:             now.Format(time.RFC3339Nano),
		Window:          domain.UsageWindowName(win.Name),
		Since:           filters.Since.Format(time.RFC3339Nano),
		Until:           filters.Until.Format(time.RFC3339Nano),
		CustomRange:     customRange,
		StepS:           int(win.Step.Seconds()),
		BarCount:        win.Bars(),
		MeasuredSince:   usageTimeStrPtr(view.snap.MeasuredSince),
		CacheEfficiency: domain.AggregateToolCacheEfficiency(toolCacheInputs),
		Filter:          &filterOut,
		FilterOptions:   &filterOptionsOut,
		Headline:        view.headline,
		Handoffs:        view.handoffs,
		Subscriptions:   view.subscriptions,
		Rhythm:          &rhythmOut,
		Compare:         &compareOut,
	})
	timer.Mark("write_json")
}

func (h *Handler) resolveUsageRange(r *http.Request, now time.Time) (since, until time.Time, win domain.UsageWindow, custom bool, err error) {
	q := r.URL.Query()
	rawFrom := strings.TrimSpace(q.Get("from"))
	rawTo := strings.TrimSpace(q.Get("to"))
	if rawFrom != "" {
		fromTime, parseErr := parseRFC3339Param(rawFrom)
		if parseErr != nil {
			return time.Time{}, time.Time{}, domain.UsageWindow{}, false, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"Invalid 'from' timestamp.",
				"Pass an RFC3339 timestamp such as 2026-12-13T22:00:00Z.",
				apiv3.FieldProblem{Name: "from", Problem: "invalid RFC3339 timestamp"},
			)
		}
		toTime := now.Truncate(time.Minute).Add(time.Minute)
		if rawTo != "" {
			parsedTo, toErr := parseRFC3339Param(rawTo)
			if toErr != nil {
				return time.Time{}, time.Time{}, domain.UsageWindow{}, false, domain.InvalidInput(
					apiv3.CodeInvalidField,
					"Invalid 'to' timestamp.",
					"Pass an RFC3339 timestamp such as 2026-12-14T10:00:00Z.",
					apiv3.FieldProblem{Name: "to", Problem: "invalid RFC3339 timestamp"},
				)
			}
			toTime = parsedTo
		}
		if !fromTime.Before(toTime) {
			return time.Time{}, time.Time{}, domain.UsageWindow{}, false, domain.InvalidInput(
				apiv3.CodeInvalidField,
				"'from' must precede 'to'.",
				"Adjust the start and end dates so 'from' is earlier than 'to'.",
				apiv3.FieldProblem{Name: "from", Problem: "must be before to"},
			)
		}
		if toTime.Sub(fromTime) > domain.MaxCustomUsageSpan {
			fromTime = toTime.Add(-domain.MaxCustomUsageSpan)
		}
		w := domain.BuildCustomUsageWindow("custom", fromTime, toTime)
		return fromTime, toTime, w, true, nil
	}

	rawWin := strings.ToLower(strings.TrimSpace(q.Get("window")))
	until = now.Truncate(time.Minute).Add(time.Minute)
	if rawWin == "all" {
		var oldest *time.Time
		if h.deps.Sessions != nil {
			oldest = h.deps.Sessions.GetOldestActivityMinute(r.Context())
		}
		since, win = domain.BuildAllUsageWindow(oldest, now)
		return since, until, win, false, nil
	}
	win = domain.ParseUsageWindow(rawWin)
	since = until.Add(-win.Span)
	return since, until, win, false, nil
}

func parseRFC3339Param(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func computeUsageQuotaShares(
	rawList []sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
) (map[int64]float64, map[string]domain.AccountQuotaDelta) {
	deltas := domain.ComputeAccountQuotaDeltas(snap.QuotaHistory)
	if len(deltas) == 0 {
		return nil, map[string]domain.AccountQuotaDelta{}
	}
	inputs := make([]domain.SessionWeightInput, 0, len(rawList))
	for _, r := range rawList {
		modelStr := ""
		if r.Model != nil {
			modelStr = strings.TrimSpace(*r.Model)
		}
		lvl := resolveUsageSessionLevelOnly(r, snap, levelChoices, levelOverrides)
		inputs = append(inputs, domain.SessionWeightInput{
			SessionID:     r.ID,
			ToolAccountID: r.ToolAccountID,
			Provider:      domain.ResolveUsageSessionProvider(r.AccountProvider, modelStr, r.AgentType, r.Adapter),
			Model:         modelStr,
			Level:         lvl,
			Input:         r.InTok,
			Output:        r.OutTok,
			CacheRead:     r.CRTok,
			CacheWrite:    r.CWTok,
		})
	}
	return domain.AttributeSessionQuotaShares(deltas, inputs)
}

func resolveUsageSessionLevelOnly(
	r sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
) string {
	if li, ok := snap.Launches[r.ID]; ok {
		if lvl := httpx.ParseActionLaunchLevel(li.ParametersRaw); lvl != "" {
			return lvl
		}
	}
	rawReasoning := httpx.EffortStringFromVal(r.Reasoning)
	if v := httpx.ResolvedSessionLevelPtr(r.Adapter, r.Model, rawReasoning, levelChoices, levelOverrides); v != nil {
		return *v
	}
	return ""
}

// sortUsageSessions sorts open sessions first, then by descending token consumption.
func sortUsageSessions(rows []sessionports.UsageSessionRow) {
	sort.Slice(rows, func(i, j int) bool {
		openI := rows[i].EndedAt == nil
		openJ := rows[j].EndedAt == nil
		if openI != openJ {
			return openI
		}
		tokI := rows[i].InTok + rows[i].OutTok + rows[i].CRTok + rows[i].CWTok
		tokJ := rows[j].InTok + rows[j].OutTok + rows[j].CRTok + rows[j].CWTok
		if tokI != tokJ {
			return tokI > tokJ
		}
		return rows[i].ID < rows[j].ID
	})
}

func addUsageAgg(m map[string]*usageAgg, key string, tok, req int64, reqReported bool) {
	a, ok := m[key]
	if !ok {
		a = &usageAgg{}
		m[key] = a
	}
	a.sessions++
	a.tokens += tok
	if reqReported {
		a.requests += req
		a.reqReported = true
	}
}

func addUsageThreadAgg(m map[int64]*usageAgg, tid, tok, req int64, reqReported bool) {
	a, ok := m[tid]
	if !ok {
		a = &usageAgg{}
		m[tid] = a
	}
	a.sessions++
	a.tokens += tok
	if reqReported {
		a.requests += req
		a.reqReported = true
	}
}

func accumulateUsageSessions(
	rawList []sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	sessionSpaces map[int64]domain.SpaceSet,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
	quotaShares map[int64]float64,
	acc *usageAccumulation,
	since, until time.Time,
	toolCacheInputs *[]domain.ToolCacheEfficiencyInput,
) {
	for _, r := range rawList {
		isOpen := r.EndedAt == nil
		if isOpen {
			acc.openCount++
		}
		cw := int64(0)
		if r.CacheWriteReported {
			cw = r.CWTok
			acc.sumCW += cw
			acc.cwReported = true
		}
		req := int64(0)
		if r.RequestsReported {
			req = r.Requests
			acc.sumReq += req
			acc.reqReported = true
		}
		tok := r.InTok + r.OutTok + r.CRTok + cw
		eng := httpx.EngineFromAgentType(r.Adapter)
		acc.sumTokens += tok
		acc.sumIn += r.InTok
		acc.sumOut += r.OutTok
		acc.sumCR += r.CRTok
		acc.engines[eng] += tok

		launcherVal, threadIDVal, threadSubjVal, levelVal := resolveUsageSessionLaunch(r, snap, levelChoices, levelOverrides, tok, acc)
		addUsageAgg(acc.repoAgg, r.Repo, tok, req, r.RequestsReported)

		modelStr := ""
		if r.Model != nil {
			modelStr = strings.TrimSpace(*r.Model)
		}
		rawReasoning := httpx.EffortStringFromVal(r.Reasoning)
		sessReasoning := domain.EffectiveMinuteReasoning("", rawReasoning, modelStr)
		sessSlices := domain.BuildSessionReasoningSlices(snap.Samples[r.ID], rawReasoning, modelStr)
		sessBars := domain.MergeUsageBars(snap.Samples[r.ID])
		acc.modelInputs = append(acc.modelInputs, domain.UsageSessionModelInput{
			Model:            modelStr,
			SessionReasoning: rawReasoning,
			Slices:           sessSlices,
			TotalTokens:      tok,
			TotalRequests:    req,
			RequestsReported: r.RequestsReported,
		})

		acc.sessionsOut = append(acc.sessionsOut, buildUsageSessionItem(
			r, snap, sessionSpaces, quotaShares,
			modelStr, sessReasoning, sessSlices, sessBars,
			eng, launcherVal, threadIDVal, threadSubjVal, levelVal,
			tok, cw, req, isOpen,
		))
		last := len(acc.sessionsOut) - 1
		if eff := domain.ComputeSessionCacheEfficiency(r.StartedAt, since, until, snap.CacheMinutes[r.ID]); eff != nil {
			acc.sessionsOut[last].CacheEfficiency = eff
			*toolCacheInputs = append(*toolCacheInputs, domain.ToolCacheEfficiencyInput{
				Tool:       r.AgentType,
				Provider:   acc.sessionsOut[last].Provider,
				Efficiency: eff,
			})
		}
	}
}

func buildUsageSessionItem(
	r sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	sessionSpaces map[int64]domain.SpaceSet,
	quotaShares map[int64]float64,
	modelStr, sessReasoning string,
	sessSlices []domain.UsageReasoningSlice,
	sessBars [][5]int64,
	eng string,
	launcherVal *string,
	threadIDVal *int64,
	threadSubjVal *string,
	levelVal *string,
	tok, cw, req int64,
	isOpen bool,
) uiUsageSessionItem {
	var quotaShareVal *float64
	if share, ok := quotaShares[r.ID]; ok {
		v := share
		quotaShareVal = &v
	}
	msgCounts := snap.MessageCounts[r.ID]
	provider := domain.ResolveUsageSessionProvider(r.AccountProvider, modelStr, r.AgentType, r.Adapter)
	// The model's own window, resolved when the measure carries none, so the
	// usage screen measures context against it instead of a fixed threshold (#1039).
	contextMax := r.ContextMax
	if contextMax == nil {
		contextMax = httpx.ResolveContextWindow(modelStr, nil, nil).Value
	}

	var levelCog *domain.CognitiveLevel
	if levelVal != nil {
		lv := domain.CognitiveLevel(*levelVal)
		levelCog = &lv
	}

	return uiUsageSessionItem{
		ID:                r.ID,
		Code:              usageStrPtr(r.Code),
		Role:              usageStrPtr(r.Role),
		Agent:             r.Agent,
		AgentType:         r.AgentType,
		Tool:              r.AgentType,
		Machine:           r.Machine,
		Repository:        r.Repo,
		Spaces:            httpx.NonNilStrings(sessionSpaces[r.ID].Keys),
		AllSpaces:         sessionSpaces[r.ID].AllSpaces,
		Model:             r.Model,
		Reasoning:         usageStrPtr(sessReasoning),
		ByReasoning:       sessSlices,
		Level:             levelCog,
		Engine:            eng,
		ToolAccountID:     r.ToolAccountID,
		Provider:          provider,
		AccountLabel:      usageStrPtr(r.AccountLabel),
		BillingTier:       usageBillingTierPtr(r.BillingTier),
		QuotaSharePct:     quotaShareVal,
		Messages:          msgCounts.InWindow,
		MessagesTotal:     msgCounts.Total,
		Launcher:          launcherVal,
		ThreadID:          threadIDVal,
		ThreadSubject:     threadSubjVal,
		Tokens:            tok,
		Input:             r.InTok,
		Output:            r.OutTok,
		CacheRead:         r.CRTok,
		CacheWrite:        cw,
		CacheWriteMeasure: apiv3.MeasureStateOf(r.CacheWriteReported),
		ContextUsed:       r.ContextUsed,
		ContextMax:        contextMax,
		ContextNature:     r.ContextNature,
		Requests:          req,
		RequestsMeasure:   apiv3.MeasureStateOf(r.RequestsReported),
		Open:              isOpen,
		StartedAt:         r.StartedAt.UTC().Format(time.RFC3339Nano),
		EndedAt:           usageTimeStrPtr(r.EndedAt),
		Bars:              sessBars,
	}
}

func resolveUsageSessionLaunch(
	r sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
	tok int64,
	acc *usageAccumulation,
) (launcherVal *string, threadIDVal *int64, threadSubjVal *string, levelVal *string) {
	if li, ok := snap.Launches[r.ID]; ok {
		req := int64(0)
		if r.RequestsReported {
			req = r.Requests
		}
		if li.Launcher != "" {
			launcher := li.Launcher
			launcherVal = &launcher
			addUsageAgg(acc.launcherAgg, li.Launcher, tok, req, r.RequestsReported)
		}
		if li.ThreadID != nil && *li.ThreadID > 0 {
			tid := *li.ThreadID
			threadIDVal = &tid
			if subj, ok := snap.ThreadSubjects[tid]; ok && subj != "" {
				threadSubjVal = &subj
			}
			addUsageThreadAgg(acc.threadAgg, tid, tok, req, r.RequestsReported)
		}
		if lvl := httpx.ParseActionLaunchLevel(li.ParametersRaw); lvl != "" {
			levelVal = &lvl
		}
	}
	if levelVal == nil {
		rawReasoning := httpx.EffortStringFromVal(r.Reasoning)
		levelVal = httpx.ResolvedSessionLevelPtr(r.Adapter, r.Model, rawReasoning, levelChoices, levelOverrides)
	}
	return launcherVal, threadIDVal, threadSubjVal, levelVal
}

func buildUsageNamedGroups(src map[string]*usageAgg, repoSlots map[string]int, withRepoColor bool, limit int) []uiUsageNamedGroup {
	type kv struct {
		name string
		agg  *usageAgg
	}
	list := make([]kv, 0, len(src))
	for k, v := range src {
		list = append(list, kv{name: k, agg: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].agg.tokens != list[j].agg.tokens {
			return list[i].agg.tokens > list[j].agg.tokens
		}
		return list[i].name < list[j].name
	})
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]uiUsageNamedGroup, 0, len(list))
	for _, item := range list {
		var colorVal *int
		if withRepoColor {
			if slot, ok := repoSlots[item.name]; ok {
				slot := slot
				colorVal = &slot
			}
		}
		out = append(out, uiUsageNamedGroup{
			Name:            item.name,
			Sessions:        item.agg.sessions,
			Tokens:          item.agg.tokens,
			Requests:        item.agg.requests,
			RequestsMeasure: apiv3.MeasureStateOf(item.agg.reqReported),
			Color:           colorVal,
		})
	}
	return out
}

func buildUsageThreadGroups(threadAgg map[int64]*usageAgg, threadSubjects map[int64]string, limit int) []uiUsageThreadGroup {
	type tidKV struct {
		id  int64
		agg *usageAgg
	}
	tidList := make([]tidKV, 0, len(threadAgg))
	for tid, v := range threadAgg {
		tidList = append(tidList, tidKV{id: tid, agg: v})
	}
	sort.Slice(tidList, func(i, j int) bool {
		if tidList[i].agg.tokens != tidList[j].agg.tokens {
			return tidList[i].agg.tokens > tidList[j].agg.tokens
		}
		return tidList[i].id < tidList[j].id
	})
	if len(tidList) > limit {
		tidList = tidList[:limit]
	}
	out := make([]uiUsageThreadGroup, 0, len(tidList))
	for _, item := range tidList {
		subj := threadSubjects[item.id]
		if subj == "" {
			subj = fmt.Sprintf("thread %d", item.id)
		}
		out = append(out, uiUsageThreadGroup{
			ID:              item.id,
			Subject:         subj,
			Sessions:        item.agg.sessions,
			Tokens:          item.agg.tokens,
			Requests:        item.agg.requests,
			RequestsMeasure: apiv3.MeasureStateOf(item.agg.reqReported),
		})
	}
	return out
}

func buildUsageModelGroups(modelInputs []domain.UsageSessionModelInput, limit int) []uiUsageModelGroup {
	modelBreakdown := domain.BuildModelReasoningBreakdown(modelInputs, limit)
	out := make([]uiUsageModelGroup, 0, len(modelBreakdown))
	for _, mb := range modelBreakdown {
		out = append(out, uiUsageModelGroup{
			Name:            mb.Name,
			Reasoning:       usageStrPtr(mb.Reasoning),
			Sessions:        mb.Sessions,
			Tokens:          mb.Tokens,
			Requests:        mb.Requests,
			RequestsMeasure: mb.RequestsMeasure,
		})
	}
	return out
}
