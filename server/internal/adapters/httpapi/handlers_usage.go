package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type usageComputedView struct {
	snap           app.UIUsageSnapshot
	rawList        []ports.UsageSessionRow
	sessionSpaces  map[int64]domain.SpaceSet
	levelChoices   []domain.LevelModelChoice
	levelOverrides []domain.UserLevelOverride
	screen         domain.UsageScreenResult
	// loadErr is set when the usage snapshot could not be read. Unknown must
	// not look like "no usage": GET /api/v3/usage returns it as an error.
	loadErr error
	// handoffs is nil when the handoffs could not be read: unknown, not "none".
	handoffs *apiv3.UsageHandoffsSummary
	// subscriptions is nil when its inputs could not be read, same reason.
	subscriptions *apiv3.UsageSubscriptionsSummary
	headline      *apiv3.UsageHeadline
}

func (rt *Router) requireUsageActor(r *http.Request) (domain.Actor, error) {
	actor, _ := ActorFromContext(r.Context())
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
	if actor.Kind == domain.ActorSession && actor.UserID > 0 && actor.SessionID > 0 {
		return actor, nil
	}
	return domain.Actor{}, domain.Forbidden(
		apiv3.CodeAccessDenied,
		"Usage access requires an authenticated operator or active agent session.",
		"Authenticate via the web interface or provide X-Odea-Session alongside X-Odea-Token.",
	)
}

func (rt *Router) parseUsageQueryFilters(r *http.Request, now time.Time) (domain.UsageWindow, bool, domain.UsageQueryFilters, error) {
	since, until, win, customRange, err := rt.resolveUsageRange(r, now)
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

// resolveUsageSessionSpaces loads session spaces. The usageSpacesFn hook is a
// test seam only: it lets contract tests run without a database.
func (rt *Router) resolveUsageSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.SpaceSet {
	if rt.usageSpacesFn != nil {
		return rt.usageSpacesFn(ctx, userID, sessionIDs)
	}
	return rt.loadSessionSpaces(ctx, userID, sessionIDs)
}

func (rt *Router) computeUsageView(
	ctx context.Context,
	actor domain.Actor,
	contextMode string,
	win domain.UsageWindow,
	filters domain.UsageQueryFilters,
) usageComputedView {
	view := usageComputedView{
		sessionSpaces: make(map[int64]domain.SpaceSet),
	}
	var domainInputs []domain.UsageScreenSessionInput

	if rt.deps.Sessions == nil {
		view.loadErr = errors.New("usage snapshot unavailable: sessions service not configured")
	} else {
		snap, err := rt.deps.Sessions.GetUIUsageSnapshot(ctx, actor.UserID, filters.Since, filters.Until, win)
		if err != nil {
			view.loadErr = fmt.Errorf("load usage snapshot: %w", err)
		} else {
			view.snap = snap
			spaceQueryIDs := make([]int64, 0, len(snap.SessionIDs)+1)
			spaceQueryIDs = append(spaceQueryIDs, snap.SessionIDs...)
			if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
				spaceQueryIDs = append(spaceQueryIDs, actor.SessionID)
			}
			view.sessionSpaces = rt.resolveUsageSessionSpaces(ctx, actor.UserID, spaceQueryIDs)
			callerSpaces, callerKnown := view.sessionSpaces[actor.SessionID]

			view.levelOverrides = rt.loadUserLevelOverridesByOwners(ctx, []int64{actor.UserID})[actor.UserID]
			view.levelChoices = rt.loadUserLevelModelChoicesByOwners(ctx, []int64{actor.UserID})[actor.UserID]

			visible := make([]ports.UsageSessionRow, 0, len(snap.Sessions))
			for _, row := range snap.Sessions {
				if domain.UsageSessionVisibleToActor(actor, callerSpaces, callerKnown, view.sessionSpaces[row.ID], contextMode) {
					visible = append(visible, row)
				}
			}
			sortUsageSessions(visible)
			view.rawList = visible
			domainInputs = buildUsageScreenInputs(visible, snap, view.levelChoices, view.levelOverrides)
		}
	}

	view.screen = domain.BuildUsageScreen(win, filters, domainInputs, view.snap.RepoSlots)
	// Subscriptions are owner-wide (accounts, paces) and cannot be bounded to
	// spaces: an agent session never gets them.
	if rt.deps.Sessions != nil && view.loadErr == nil && actor.Kind != domain.ActorSession {
		now := rt.deps.Clock.Now().UTC()
		if data, err := rt.deps.Sessions.GetUsageSubscriptionsData(ctx, actor.UserID, now); err == nil {
			sub := domain.BuildUsageSubscriptions(data.Accounts, data.History, data.Volumes, now.Add(-24*time.Hour), now)
			view.subscriptions = &sub
		}
	}
	// Handoffs are counted for the whole owner and cannot be bounded to spaces:
	// an agent session never gets them, so it cannot learn what its spaces hide.
	if view.snap.HandoffsLoaded && actor.Kind != domain.ActorSession {
		hs := domain.BuildUsageHandoffs(usageHandoffInputs(view.snap.Handoffs), filters.Since, filters.Until)
		view.handoffs = &hs
	}
	rt.attachUsageLineage(ctx, actor, contextMode, &view)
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

func usageHandoffInputs(rows []ports.HandoffUsageRow) []domain.UsageHandoffInput {
	out := make([]domain.UsageHandoffInput, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.UsageHandoffInput{
			Trigger:     domain.HandoffTrigger(r.TriggerKind),
			State:       domain.HandoffState(r.State),
			EndMode:     r.EndMode,
			RequestedAt: r.RequestedAt,
			DoneAt:      r.DoneAt,
		})
	}
	return out
}

func buildUsageScreenInputs(
	rows []ports.UsageSessionRow,
	snap app.UIUsageSnapshot,
	levelChoices []domain.LevelModelChoice,
	levelOverrides []domain.UserLevelOverride,
) []domain.UsageScreenSessionInput {
	out := make([]domain.UsageScreenSessionInput, 0, len(rows))
	for _, r := range rows {
		modelStr := ""
		if r.Model != nil {
			modelStr = strings.TrimSpace(*r.Model)
		}
		rawReasoning := effortStringFromVal(r.Reasoning)
		sessReasoning := domain.EffectiveMinuteReasoning("", rawReasoning, modelStr)
		launcherVal, threadIDVal, threadSubjVal, levelCog := resolveUsageInputLaunchAndLevel(r, snap, rawReasoning, levelChoices, levelOverrides)
		contextMax := r.ContextMax
		if contextMax == nil {
			contextMax = resolveContextWindow(modelStr, nil, nil).Value
		}

		out = append(out, domain.UsageScreenSessionInput{
			ID:                 r.ID,
			Code:               r.Code,
			Role:               r.Role,
			Agent:              r.Agent,
			Tool:               r.AgentType,
			Machine:            r.Machine,
			Repository:         r.Repo,
			Model:              r.Model,
			Reasoning:          sessReasoning,
			Level:              levelCog,
			ToolAccountID:      r.ToolAccountID,
			Provider:           domain.ResolveUsageSessionProvider(r.AccountProvider, modelStr, r.AgentType, r.Adapter),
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
		})
	}
	return out
}

func resolveUsageInputLaunchAndLevel(
	r ports.UsageSessionRow,
	snap app.UIUsageSnapshot,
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
		if lvl := parseActionLaunchLevel(li.ParametersRaw); lvl != "" {
			levelStr = &lvl
		}
	}
	if levelStr == nil {
		levelStr = resolvedSessionLevelPtr(r.Adapter, r.Model, rawReasoning, levelChoices, levelOverrides)
	}
	if levelStr != nil {
		lv := apiv3.CognitiveLevel(*levelStr)
		levelCog = &lv
	}
	return launcherVal, threadIDVal, threadSubjVal, levelCog
}

func (rt *Router) handleUsage(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUsageActor(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	contextMode, err := rt.contextModeParam(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	now := rt.deps.Clock.Now().UTC()
	win, _, filters, err := rt.parseUsageQueryFilters(r, now)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	view := rt.computeUsageView(r.Context(), actor, contextMode, win, filters)
	if view.loadErr != nil {
		WriteError(w, r, rt.deps.Logger, view.loadErr)
		return
	}
	sessions := make([]apiv3.UsageSessionItem, 0, len(view.screen.Sessions))
	for _, s := range view.screen.Sessions {
		sessions = append(sessions, s.Item)
	}
	WriteJSON(w, http.StatusOK, apiv3.UsageResponse{
		Now:           now.Format(time.RFC3339Nano),
		Filter:        view.screen.Filter,
		Handoffs:      view.handoffs,
		Headline:      view.headline,
		Subscriptions: view.subscriptions,
		Rhythm:        view.screen.Rhythm,
		Compare:       view.screen.Compare,
		Sessions:      sessions,
	})
}

// attachUsageLineage fills the lineage of the sessions that took part in a
// handoff chain. A chain can run through sessions of other spaces, which an
// agent must not see: an agent session never gets lineage. A failed read leaves
// the lineage absent, never an empty chain.
func (rt *Router) attachUsageLineage(ctx context.Context, actor domain.Actor, contextMode string, view *usageComputedView) {
	if rt.deps.Sessions == nil || view.loadErr != nil || actor.Kind == domain.ActorSession || len(view.screen.Sessions) == 0 {
		return
	}
	ids := make([]int64, 0, len(view.screen.Sessions))
	for _, s := range view.screen.Sessions {
		ids = append(ids, s.Item.ID)
	}
	data, err := rt.deps.Sessions.GetUsageLineage(ctx, actor.UserID, ids)
	if err != nil {
		return
	}
	visible := rt.lineageVisibility(ctx, actor.UserID, data, contextMode)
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
func (rt *Router) lineageVisibility(ctx context.Context, userID int64, data app.UsageLineageData, contextMode string) func(int64) bool {
	ids := make([]int64, 0, len(data.Sessions))
	for _, s := range data.Sessions {
		ids = append(ids, s.ID)
	}
	spaces := rt.resolveUsageSessionSpaces(ctx, userID, ids)
	return func(id int64) bool {
		return domain.SpaceSetVisible(spaces[id], contextMode)
	}
}
