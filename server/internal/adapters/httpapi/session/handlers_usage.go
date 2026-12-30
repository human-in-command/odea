package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	sessionports "odea/server/internal/ports/session"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/reqcache"
	"odea/shared/apiv3"
)

type usageComputedView struct {
	snap           sessionapp.UIUsageSnapshot
	rawList        []sessionports.UsageSessionRow
	sessionSpaces  map[int64]domain.SpaceSet
	checkedSpaces  map[int64]bool
	levelChoices   []domain.LevelModelChoice
	levelOverrides []domain.UserLevelOverride
	screen         domain.UsageScreenResult
	// loadErr is set when the usage snapshot could not be read. Unknown must
	// not look like "no usage": GET /api/v3/usage returns it as an error.
	loadErr error
	// handoffs is nil when the handoffs could not be read: unknown, not "none".
	handoffs *apiv3.UsageHandoffsSummary
	// subscriptions is nil when its inputs could not be read, same reason.
	subscriptions  *apiv3.UsageSubscriptionsSummary
	headline       *apiv3.UsageHeadline
	quotaEstimates []apiv3.UsagePaidQuotaEstimate
	quotaShares    map[int64]float64
	quotaMargins   map[int64]float64
	// unread names the secondary reads that failed.
	unread []apiv3.UnreadPart
}

func (h *Handler) requireUsageActor(r *http.Request) (domain.Actor, error) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		return domain.Actor{}, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required for usage endpoints.",
			"Provide X-Odea-Token with X-Odea-Session or sign in via the web interface.",
		)
	}
	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		return actor, nil
	}
	if actor.Kind == domain.ActorSession && actor.UserID > 0 && actor.SessionID > 0 && !domain.IsGuestAgentType(actor.AgentType) {
		return actor, nil
	}
	return domain.Actor{}, domain.Forbidden(
		apiv3.CodeAccessDenied,
		"Usage access requires an authenticated operator or active agent session.",
		"Authenticate via the web interface or provide X-Odea-Session alongside X-Odea-Token.",
	)
}

func parseIncludeSubscriptionsParam(r *http.Request) (bool, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("include_subscriptions"))
	switch strings.ToLower(raw) {
	case "", "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	default:
		return false, invalidUsageField("include_subscriptions", raw, "Use true or false.")
	}
}

func (h *Handler) parseUsageQueryFilters(r *http.Request, now time.Time) (domain.UsageWindow, bool, domain.UsageQueryFilters, error) {
	since, until, win, customRange, err := h.resolveUsageRange(r, now)
	if err != nil {
		return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, err
	}
	q := r.URL.Query()
	filters := domain.UsageQueryFilters{
		Window:  domain.UsageWindowName(win.Name),
		Since:   since,
		Until:   until,
		Metric:  apiv3.UsageMetricCalls,
		GroupBy: apiv3.UsageGroupByBillingTier,
	}

	sliceFrom, sliceTo, err := parseUsageSliceParams(q.Get("slice_from"), q.Get("slice_to"), since, until)
	if err != nil {
		return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, err
	}
	filters.SliceFrom = sliceFrom
	filters.SliceTo = sliceTo

	if raw := strings.TrimSpace(q.Get("billing_tier")); raw != "" {
		tier, parseErr := apiv3.ParseUsageBillingTierFilter(raw)
		if parseErr != nil {
			return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, invalidUsageField("billing_tier", raw, "Use one of: all, paid, free, local.")
		}
		filters.BillingTier = tier
	}
	if raw := strings.TrimSpace(q.Get("tool_account_id")); raw != "" {
		id, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || id <= 0 {
			return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, invalidUsageField("tool_account_id", raw, "Pass a positive integer tool_account_id.")
		}
		filters.ToolAccountID = &id
	}
	if raw := strings.TrimSpace(q.Get("project")); raw != "" {
		filters.Project = &raw
	}
	if raw := strings.ToLower(strings.TrimSpace(q.Get("tool"))); raw != "" {
		filters.Tool = &raw
	}
	if raw := strings.ToLower(strings.TrimSpace(q.Get("level"))); raw != "" {
		lv := apiv3.CognitiveLevel(raw)
		if !lv.Valid() {
			return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, invalidUsageField("level", raw, "Use one of: basic, standard, advanced, expert, max.")
		}
		filters.Level = &lv
	}
	if raw := strings.TrimSpace(q.Get("metric")); raw != "" {
		m, parseErr := apiv3.ParseUsageMetric(raw)
		if parseErr != nil {
			return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, invalidUsageField("metric", raw, "Use one of: calls, input, cache_write, cache_read, output.")
		}
		filters.Metric = m
	}
	if raw := strings.TrimSpace(q.Get("group_by")); raw != "" {
		g, parseErr := apiv3.ParseUsageGroupBy(raw)
		if parseErr != nil {
			return domain.UsageWindow{}, false, domain.UsageQueryFilters{}, invalidUsageField("group_by", raw, "Use one of: level, billing_tier, tool, account, model, project, thread, session.")
		}
		filters.GroupBy = g
	}
	return win, customRange, filters, nil
}

func parseUsageSliceParams(rawFrom, rawTo string, since, until time.Time) (*time.Time, *time.Time, error) {
	sfRaw := strings.TrimSpace(rawFrom)
	stRaw := strings.TrimSpace(rawTo)
	if sfRaw == "" && stRaw == "" {
		return nil, nil, nil
	}
	if sfRaw == "" || stRaw == "" {
		return nil, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Both 'slice_from' and 'slice_to' are required together.",
			"Pass both RFC3339 timestamps or omit both to inspect the full window.",
			apiv3.FieldProblem{Name: "slice_from", Problem: "must be paired with slice_to"},
		)
	}
	sf, err := parseRFC3339Param(sfRaw)
	if err != nil {
		return nil, nil, invalidUsageField("slice_from", sfRaw, "Pass an RFC3339 timestamp.")
	}
	st, err := parseRFC3339Param(stRaw)
	if err != nil {
		return nil, nil, invalidUsageField("slice_to", stRaw, "Pass an RFC3339 timestamp.")
	}
	if !sf.Before(st) {
		return nil, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"'slice_from' must precede 'slice_to'.",
			"Adjust the slice bounds so slice_from is earlier than slice_to.",
			apiv3.FieldProblem{Name: "slice_from", Problem: "must be before slice_to"},
		)
	}
	if !st.After(since) || !sf.Before(until) {
		return nil, nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Selected slice does not overlap the active window.",
			"Pick slice bounds inside [from, to).",
			apiv3.FieldProblem{Name: "slice_from", Problem: "outside window"},
		)
	}
	return &sf, &st, nil
}

func invalidUsageField(field, raw, whatToDo string) error {
	return domain.InvalidInput(
		apiv3.CodeInvalidField,
		"Invalid '"+field+"' value: "+raw+".",
		whatToDo,
		apiv3.FieldProblem{Name: field, Problem: "invalid value"},
	)
}

// resolveUsageSessionSpaces loads session spaces with the parts that could not be read.
// The Deps hook is a test seam only: it lets contract tests run without a database.
func (h *Handler) resolveUsageSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	if h.deps.ResolveSessionSpacesForUsage != nil {
		return h.deps.ResolveSessionSpacesForUsage(ctx, userID, sessionIDs), nil
	}
	if h.deps.LoadSessionSpaces == nil {
		return map[int64]domain.SpaceSet{}, nil
	}
	return h.deps.LoadSessionSpaces(ctx, userID, sessionIDs)
}

func (h *Handler) resolveInitialUsageSpaces(
	ctx context.Context,
	actor domain.Actor,
	sessions []sessionports.UsageSessionRow,
) (map[int64]domain.SpaceSet, map[int64]bool, []apiv3.UnreadPart) {
	checked := make(map[int64]bool, len(sessions)+1)
	if h.deps.ResolveSessionSpacesForUsage != nil {
		ids := make([]int64, 0, len(sessions)+1)
		for _, s := range sessions {
			ids = append(ids, s.ID)
			checked[s.ID] = true
		}
		if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
			ids = append(ids, actor.SessionID)
			checked[actor.SessionID] = true
		}
		return h.deps.ResolveSessionSpacesForUsage(ctx, actor.UserID, ids), checked, nil
	}
	out := make(map[int64]domain.SpaceSet, len(sessions)+1)
	if h.deps.LoadProjectIndex == nil || h.deps.LoadSessionSpaces == nil || actor.UserID <= 0 {
		return out, checked, nil
	}
	var projRows []httpx.SessionProjectRow
	var missingIDs []int64
	for _, s := range sessions {
		checked[s.ID] = true
		if s.MachineID > 0 {
			projRows = append(projRows, httpx.SessionProjectRow{
				SessionID:    s.ID,
				MachineOwner: actor.UserID,
				Input: domain.SessionProjectInput{
					RepositoryID: s.RepositoryID,
					Remote:       s.RepoRemote,
					RepoRoot:     s.RepoRoot,
					CWD:          s.CWD,
					AgentRepo:    s.AgentRepo,
					MachineID:    s.MachineID,
				},
			})
		} else {
			missingIDs = append(missingIDs, s.ID)
		}
	}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 && !checked[actor.SessionID] {
		checked[actor.SessionID] = true
		missingIDs = append(missingIDs, actor.SessionID)
	}
	unread := sessionapp.NewUnreadParts(h.deps.Logger)
	if len(projRows) > 0 {
		idx, err := h.deps.LoadProjectIndex(ctx, actor.UserID)
		if unread.Read(ctx, apiv3.UnreadPartProjectIndex, err) {
			out = httpx.ResolveSessionSpacesFromRows(actor.UserID, idx, projRows)
		} else {
			// an unreadable project index hides these sessions under a space filter
			for sid, ss := range httpx.UnreadableSpaces(sessionIDsOf(projRows)) {
				out[sid] = ss
			}
		}
	}
	if len(missingIDs) > 0 {
		missing, missingUnread := h.deps.LoadSessionSpaces(ctx, actor.UserID, missingIDs)
		unread.Add(missingUnread...)
		for sid, ss := range missing {
			out[sid] = ss
		}
	}
	return out, checked, unread.List()
}

type usageViewOptions struct {
	IncludeSubscriptions bool
	IncludeCacheMinutes  bool
	IncludeMessageCounts bool
	IncludeLineage       bool
}

func (h *Handler) computeUsageView(
	ctx context.Context,
	actor domain.Actor,
	contextMode string,
	win domain.UsageWindow,
	filters domain.UsageQueryFilters,
	now time.Time,
	opts usageViewOptions,
	timer *httpx.StageTimer,
) usageComputedView {
	view := usageComputedView{
		sessionSpaces: make(map[int64]domain.SpaceSet),
		checkedSpaces: make(map[int64]bool),
	}
	var domainInputs []domain.UsageScreenSessionInput

	var subDataOut *sessionapp.UsageSubscriptionsData
	if h.deps.Sessions == nil {
		view.loadErr = errors.New("usage snapshot unavailable: sessions service not configured")
	} else {
		snap, subData, err := h.deps.Sessions.GetUIUsageViewData(ctx, actor.UserID, filters.Since, filters.Until, win, now, sessionapp.UIUsageViewOptions{
			IncludeSubscriptions: opts.IncludeSubscriptions,
			IncludeCacheMinutes:  opts.IncludeCacheMinutes,
			IncludeMessageCounts: opts.IncludeMessageCounts,
		})
		timer.Mark("snapshot")
		if err != nil {
			view.loadErr = fmt.Errorf("load usage snapshot: %w", err)
		} else {
			subDataOut = subData
			view.snap = snap
			view.unread = usageUnreadFor(actor, snap.Unread)
			var spaceUnread []apiv3.UnreadPart
			view.sessionSpaces, view.checkedSpaces, spaceUnread = h.resolveInitialUsageSpaces(ctx, actor, snap.Sessions)
			view.unread = append(view.unread, spaceUnread...)
			callerSpaces, callerKnown := view.sessionSpaces[actor.SessionID]

			view.levelOverrides = h.reads().LoadUserLevelOverridesByOwners(ctx, []int64{actor.UserID})[actor.UserID]
			view.levelChoices = h.reads().LoadUserLevelModelChoicesByOwners(ctx, []int64{actor.UserID})[actor.UserID]

			visible := make([]sessionports.UsageSessionRow, 0, len(snap.Sessions))
			for _, row := range snap.Sessions {
				if domain.UsageSessionVisibleToActor(actor, callerSpaces, callerKnown, view.sessionSpaces[row.ID], contextMode) {
					visible = append(visible, row)
				}
			}
			sortUsageSessions(visible)
			view.rawList = visible
			domainInputs = buildUsageScreenInputs(visible, snap, view.levelChoices, view.levelOverrides)
			if subData != nil {
				sub := domain.BuildUsageSubscriptions(subData.Accounts, subData.History, subData.Volumes, now.Add(-24*time.Hour), now)
				view.subscriptions = &sub
			}
			timer.Mark("spaces_and_subs")
		}
	}

	view.screen = domain.BuildUsageScreen(win, filters, domainInputs, view.snap.RepoSlots)
	if view.loadErr == nil && actor.Kind != domain.ActorSession {
		attachComputedQuotaEstimates(&view, subDataOut, filters)
	}
	// Handoffs are counted for the whole owner and cannot be bounded to spaces:
	// an agent session never gets them, so it cannot learn what its spaces hide.
	if view.snap.HandoffsLoaded && actor.Kind != domain.ActorSession {
		hs := domain.BuildUsageHandoffs(usageHandoffInputs(view.snap.Handoffs), filters.Since, filters.Until)
		view.handoffs = &hs
	}
	if opts.IncludeLineage {
		h.attachUsageLineage(ctx, actor, contextMode, &view)
		timer.Mark("lineage")
	}
	if view.loadErr == nil {
		items := make([]apiv3.UsageSessionItem, 0, len(view.screen.Sessions))
		for _, sess := range view.screen.Sessions {
			items = append(items, sess.Item)
		}
		hl := domain.BuildUsageHeadline(items, view.screen.Compare.Total, view.subscriptions, view.handoffs, filters.Since, filters.Until)
		view.headline = &hl
	}
	return view
}

func usageHandoffInputs(rows []sessionports.HandoffUsageRow) []domain.UsageHandoffInput {
	out := make([]domain.UsageHandoffInput, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.UsageHandoffInput{
			Trigger:       domain.HandoffTrigger(r.TriggerKind),
			State:         domain.HandoffState(r.State),
			EndMode:       r.EndMode,
			RequestedAt:   r.RequestedAt,
			DoneAt:        r.DoneAt,
			DepositedAt:   r.DepositedAt,
			WakeAttempted: r.WakeAttempted,
		})
	}
	return out
}

func buildUsageScreenInputs(
	rows []sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
) []domain.UsageScreenSessionInput {
	out := make([]domain.UsageScreenSessionInput, 0, len(rows))
	for _, r := range rows {
		modelStr := ""
		if r.Model != nil {
			modelStr = strings.TrimSpace(*r.Model)
		}
		rawReasoning := httpx.EffortStringFromVal(r.Reasoning)
		sessReasoning := domain.EffectiveMinuteReasoning("", rawReasoning, modelStr)
		launcherVal, threadIDVal, threadSubjVal, levelCog := resolveUsageInputLaunchAndLevel(r, snap, rawReasoning, levelChoices, levelOverrides)
		contextMax := r.ContextMax
		if contextMax == nil {
			contextMax = httpx.ResolveContextWindow(modelStr, nil, nil).Value
		}

		out = append(out, domain.UsageScreenSessionInput{
			ID:                 r.ID,
			Code:               r.Code,
			Role:               r.Role,
			Agent:              r.Agent,
			Tool:               resolvedUsageTool(r.AgentType, r.Adapter),
			Machine:            r.Machine,
			Repository:         r.Repo,
			Model:              r.Model,
			Reasoning:          sessReasoning,
			Level:              levelCog,
			ToolAccountID:      r.ToolAccountID,
			Provider:           domain.ResolveUsageSessionProvider(r.AccountProvider, r.AgentType, r.Adapter),
			AccountLabel:       r.AccountLabel,
			BillingTier:        usageBillingTierPtr(r.BillingTier),
			Launcher:           launcherVal,
			ThreadID:           threadIDVal,
			ThreadSubject:      threadSubjVal,
			ContextUsed:        r.ContextUsed,
			ContextMax:         contextMax,
			ContextNature:      r.ContextNature,
			Open:               r.EndedAt == nil,
			StartedAt:          r.StartedAt,
			EndedAt:            r.EndedAt,
			FullWindowMeasures: domain.NewUsageMeasureTotals(r.InTok, r.OutTok, r.CRTok, r.CWTok, r.CacheWriteReported, r.Requests, r.RequestsReported),
			Samples:            snap.Samples[r.ID],
			CostMinutes:        snap.CostMinutes[r.ID],
		})
	}
	return out
}

func resolveUsageInputLaunchAndLevel(
	r sessionports.UsageSessionRow,
	snap sessionapp.UIUsageSnapshot,
	rawReasoning string,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
) (launcherVal *string, threadIDVal *int64, threadSubjVal *string, levelCog *apiv3.CognitiveLevel) {
	var levelStr *string
	if li, ok := snap.Launches[r.ID]; ok {
		launcherVal = usageStrPtr(li.Launcher)
		if li.ThreadID != nil && *li.ThreadID > 0 {
			tid := *li.ThreadID
			threadIDVal = &tid
			if subj, ok := snap.ThreadSubjects[tid]; ok {
				threadSubjVal = usageStrPtr(subj)
			}
		}
		if lvl := httpx.ParseActionLaunchLevel(li.ParametersRaw); lvl != "" {
			levelStr = &lvl
		}
	}
	if levelStr == nil {
		levelStr = httpx.ResolvedSessionLevelPtr(r.Adapter, r.Model, rawReasoning, levelChoices, levelOverrides)
	}
	if levelStr != nil {
		lv := apiv3.CognitiveLevel(*levelStr)
		levelCog = &lv
	}
	return launcherVal, threadIDVal, threadSubjVal, levelCog
}

func (h *Handler) handleUsageSubscriptions(writer http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUsageActor(req)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	if h.deps.ComputeUsageSubscriptions == nil {
		httpx.WriteError(writer, req, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"Subscriptions data is unavailable.",
			"Retry when the database is available.",
		))
		return
	}
	now := h.deps.Clock.Now().UTC()
	resp, err := h.deps.ComputeUsageSubscriptions(req.Context(), actor.UserID, now)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, resp)
}

func (h *Handler) handleUsage(w http.ResponseWriter, r *http.Request) {
	ctx, timer := httpx.NewStageTimer(reqcache.WithProjectIndexes(httpx.WithPublicNameCache(r.Context())))
	r = r.WithContext(ctx)

	actor, err := h.requireUsageActor(r)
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
	win, _, filters, err := h.parseUsageQueryFilters(r, now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	view := h.computeUsageView(r.Context(), actor, contextMode, win, filters, now, usageViewOptions{
		IncludeSubscriptions: actor.Kind != domain.ActorSession,
		IncludeCacheMinutes:  false,
		IncludeMessageCounts: false,
		IncludeLineage:       true,
	}, timer)
	if view.loadErr != nil {
		httpx.WriteError(w, r, h.deps.Logger, view.loadErr)
		return
	}
	sessions := make([]apiv3.UsageSessionItem, 0, len(view.screen.Sessions))
	for _, s := range view.screen.Sessions {
		sessions = append(sessions, s.Item)
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.UsageResponse{
		Now:            now.Format(time.RFC3339Nano),
		Filter:         view.screen.Filter,
		Handoffs:       view.handoffs,
		Headline:       view.headline,
		Subscriptions:  view.subscriptions,
		QuotaEstimates: view.quotaEstimates,
		Rhythm:         view.screen.Rhythm,
		Compare:        view.screen.Compare,
		Sessions:       sessions,
		Unread:         view.unread,
	})
	timer.Mark("write_json")
}

// attachUsageLineage fills the lineage of the sessions that took part in a
// handoff chain. A chain can run through sessions of other spaces, which an
// agent must not see: an agent session never gets lineage. A failed read leaves
// the lineage absent, never an empty chain.
func (h *Handler) attachUsageLineage(ctx context.Context, actor domain.Actor, contextMode string, view *usageComputedView) {
	if h.deps.Sessions == nil || view.loadErr != nil || actor.Kind == domain.ActorSession || len(view.screen.Sessions) == 0 {
		return
	}
	ids := make([]int64, 0, len(view.screen.Sessions))
	for _, s := range view.screen.Sessions {
		ids = append(ids, s.Item.ID)
	}
	data, err := h.deps.Sessions.GetUsageLineage(ctx, actor.UserID, ids)
	if err != nil {
		view.unread = h.noteUnread(ctx, view.unread, apiv3.UnreadPartSessionLineage, err)
		return
	}
	lineageUnread := sessionapp.NewUnreadParts(h.deps.Logger)
	visible := h.lineageVisibilityWithCache(ctx, actor.UserID, data, contextMode, view.sessionSpaces, view.checkedSpaces, lineageUnread)
	// the same failed read may already be named: each part is kept once
	lineageUnread.Add(view.unread...)
	view.unread = lineageUnread.List()
	for i := range view.screen.Sessions {
		item := &view.screen.Sessions[i].Item
		if steps := domain.BuildUsageLineage(item.ID, data.Edges, data.Sessions, visible); steps != nil {
			n := len(steps)
			item.Lineage, item.LineageCount = steps, &n
		}
	}
}

// lineageVisibility returns the predicate telling whether a session of a chain
// is visible under the requested context, with the same rule as the session
// list: a session without resolved spaces is judged as unclassified.
func (h *Handler) lineageVisibility(ctx context.Context, userID int64, data sessionapp.UsageLineageData, contextMode string, unread *sessionapp.UnreadParts) func(int64) bool {
	return h.lineageVisibilityWithCache(ctx, userID, data, contextMode, make(map[int64]domain.SpaceSet), make(map[int64]bool), unread)
}

func (h *Handler) lineageVisibilityWithCache(
	ctx context.Context,
	userID int64,
	data sessionapp.UsageLineageData,
	contextMode string,
	knownSpaces map[int64]domain.SpaceSet,
	checkedSpaces map[int64]bool,
	unread *sessionapp.UnreadParts,
) func(int64) bool {
	var missing []int64
	for _, s := range data.Sessions {
		if !checkedSpaces[s.ID] {
			missing = append(missing, s.ID)
		}
	}
	if len(missing) > 0 {
		missingSpaces, missingUnread := h.resolveUsageSessionSpaces(ctx, userID, missing)
		unread.Add(missingUnread...)
		for sid, ss := range missingSpaces {
			knownSpaces[sid] = ss
		}
		for _, sid := range missing {
			checkedSpaces[sid] = true
		}
	}
	return func(id int64) bool {
		return domain.SpaceSetVisible(knownSpaces[id], contextMode)
	}
}

// noteUnread adds a failed read of the handler to the parts of an answer.
func (h *Handler) noteUnread(ctx context.Context, parts []apiv3.UnreadPart, part apiv3.UnreadPart, err error) []apiv3.UnreadPart {
	unread := sessionapp.NewUnreadParts(h.deps.Logger)
	unread.Read(ctx, part, err)
	return append(parts, unread.List()...)
}
