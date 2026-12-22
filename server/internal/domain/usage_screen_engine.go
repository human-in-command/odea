package domain

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// UsageScreenSessionInput carries the normalized session metadata, resolved
// attributes, full-window measures, and bar-bucketed samples for one session.
type UsageScreenSessionInput struct {
	ID                 int64
	Code               string
	Role               string
	Agent              string
	Tool               string
	Machine            string
	Repository         string
	Model              *string
	Reasoning          string
	Level              *apiv3.CognitiveLevel
	ToolAccountID      *int64
	Provider           string
	AccountLabel       string
	BillingTier        *apiv3.BillingTier
	Launcher           *string
	ThreadID           *int64
	ThreadSubject      *string
	ContextUsed        *int
	ContextMax         *int
	ContextNature      *string
	Open               bool
	StartedAt          time.Time
	EndedAt            *time.Time
	FullWindowMeasures apiv3.UsageMeasureTotals
	Samples            []UsageMinuteSample
	CostMinutes        []UsageCostMinute
}

// UsageQueryFilters holds the validated query filters shared by the web screen
// and `odea usage`.
type UsageQueryFilters struct {
	Window        apiv3.UsageWindowName
	Since         time.Time
	Until         time.Time
	SliceFrom     *time.Time
	SliceTo       *time.Time
	BillingTier   *apiv3.BillingTier
	ToolAccountID *int64
	Project       *string
	Tool          *string
	Level         *apiv3.CognitiveLevel
	Metric        apiv3.UsageMetric
	GroupBy       apiv3.UsageGroupBy
}

// UsageScreenSession pairs a computed UsageSessionItem with its original index
// in the input slice so callers can enrich legacy fields without mismatching.
type UsageScreenSession struct {
	SourceIndex int
	Item        apiv3.UsageSessionItem
}

// UsageScreenResult is the pure domain output shared by GET /api/v3/usage and
// GET /api/v3/ui/usage for filters, rhythm, compare, and sessions.
type UsageScreenResult struct {
	Filter        apiv3.UsageFilterState
	FilterOptions apiv3.UsageFilterOptions
	Rhythm        apiv3.UsageRhythm
	Compare       apiv3.UsageCompare
	Sessions      []UsageScreenSession
}

type usageGroupMeta struct {
	Key           string
	Label         string
	BillingTier   *apiv3.BillingTier
	ToolAccountID *int64
	Color         *int
}

type indexedUsageInput struct {
	idx int
	in  UsageScreenSessionInput
}

// BuildUsageScreen runs the single shared calculation for filters, rhythm bars,
// per-bar medians, slice selection, Compare aggregation, and session rows.
// The invariant sum(Sessions) == Compare.Total holds across all combinations of
// filters, slices, and group_by dimensions.
func BuildUsageScreen(
	win UsageWindow,
	filters UsageQueryFilters,
	inputs []UsageScreenSessionInput,
	repoSlots map[string]int,
) UsageScreenResult {
	filterOptions := buildUsageFilterOptions(inputs)
	filtered := make([]indexedUsageInput, 0, len(inputs))
	for i, in := range inputs {
		if matchesUsageFilters(in, filters) {
			filtered = append(filtered, indexedUsageInput{idx: i, in: in})
		}
	}

	barCount := win.Bars()
	if barCount < 1 {
		barCount = 1
	}

	bars := buildUsageRhythmBars(win, filters, filtered, barCount, repoSlots)
	median := ComputeUsageBarMedians(bars)

	var sliceRange *apiv3.UsageSliceRange
	var sliceFromStr, sliceToStr *string
	startBar, endBar := 0, barCount-1
	hasSlice := filters.SliceFrom != nil && filters.SliceTo != nil
	if hasSlice {
		startBar, endBar = resolveSliceBarBounds(filters.Since, win.Step, barCount, *filters.SliceFrom, *filters.SliceTo)
		sf := filters.Since.Add(time.Duration(startBar) * win.Step).UTC().Format(time.RFC3339Nano)
		st := sliceBarEnd(filters.Since, filters.Until, win.Step, endBar).UTC().Format(time.RFC3339Nano)
		sliceFromStr = &sf
		sliceToStr = &st
	}

	activeSessions := make([]UsageScreenSession, 0, len(filtered))
	activeInputs := make([]UsageScreenSessionInput, 0, len(filtered))
	activeMeasures := make([]apiv3.UsageMeasureTotals, 0, len(filtered))
	for _, entry := range filtered {
		var m apiv3.UsageMeasureTotals
		if hasSlice {
			var sliceList []apiv3.UsageMeasureTotals
			for _, s := range entry.in.Samples {
				if int(s.Bar) >= startBar && int(s.Bar) <= endBar {
					sliceList = append(sliceList, sampleToMeasureTotals(s))
				}
			}
			if len(sliceList) == 0 {
				continue
			}
			m = SumUsageMeasures(sliceList)
		} else {
			m = entry.in.FullWindowMeasures
		}
		activeSessions = append(activeSessions, UsageScreenSession{
			SourceIndex: entry.idx,
			Item:        buildUsageAPISessionItem(entry.in, m, costMinutesForRange(entry.in.CostMinutes, hasSlice, startBar, endBar)),
		})
		activeInputs = append(activeInputs, entry.in)
		activeMeasures = append(activeMeasures, m)
	}

	order := sortActiveSessions(activeSessions)
	sortedSessions := make([]UsageScreenSession, len(order))
	sortedInputs := make([]UsageScreenSessionInput, len(order))
	sortedMeasures := make([]apiv3.UsageMeasureTotals, len(order))
	for i, pos := range order {
		sortedSessions[i] = activeSessions[pos]
		sortedInputs[i] = activeInputs[pos]
		sortedMeasures[i] = activeMeasures[pos]
	}

	compare := buildUsageCompare(filters.GroupBy, filters.Metric, sortedInputs, sortedMeasures, repoSlots)

	if hasSlice {
		sliceRange = &apiv3.UsageSliceRange{
			From:     *sliceFromStr,
			To:       *sliceToStr,
			StartBar: startBar,
			EndBar:   endBar,
			Sessions: len(sortedSessions),
			Measures: compare.Total,
		}
	}

	return UsageScreenResult{
		Filter: apiv3.UsageFilterState{
			Window:        filters.Window,
			From:          filters.Since.UTC().Format(time.RFC3339Nano),
			To:            filters.Until.UTC().Format(time.RFC3339Nano),
			SliceFrom:     sliceFromStr,
			SliceTo:       sliceToStr,
			BillingTier:   filters.BillingTier,
			ToolAccountID: filters.ToolAccountID,
			Project:       filters.Project,
			Tool:          filters.Tool,
			Level:         filters.Level,
			Metric:        filters.Metric,
			GroupBy:       filters.GroupBy,
		},
		FilterOptions: filterOptions,
		Rhythm: apiv3.UsageRhythm{
			StepS:    int(win.Step.Seconds()),
			BarCount: barCount,
			Bars:     bars,
			Median:   median,
			Slice:    sliceRange,
		},
		Compare:  compare,
		Sessions: sortedSessions,
	}
}

func matchesUsageFilters(in UsageScreenSessionInput, f UsageQueryFilters) bool {
	if f.BillingTier != nil {
		if in.BillingTier == nil || *in.BillingTier != *f.BillingTier {
			return false
		}
	}
	if f.ToolAccountID != nil {
		if in.ToolAccountID == nil || *in.ToolAccountID != *f.ToolAccountID {
			return false
		}
	}
	if f.Project != nil {
		if strings.TrimSpace(in.Repository) != strings.TrimSpace(*f.Project) {
			return false
		}
	}
	if f.Tool != nil {
		if !strings.EqualFold(strings.TrimSpace(in.Tool), strings.TrimSpace(*f.Tool)) {
			return false
		}
	}
	if f.Level != nil {
		if in.Level == nil || *in.Level != *f.Level {
			return false
		}
	}
	return true
}

func sampleToMeasureTotals(s UsageMinuteSample) apiv3.UsageMeasureTotals {
	cwRep := s.CacheWriteReported || s.CacheWrite > 0
	reqRep := s.RequestsReported || s.Requests > 0
	cw := int64(0)
	if cwRep {
		cw = s.CacheWrite
	}
	req := int64(0)
	if reqRep {
		req = s.Requests
	}
	return NewUsageMeasureTotals(s.Input, s.Output, s.CacheRead, cw, cwRep, req, reqRep)
}

func buildUsageRhythmBars(
	win UsageWindow,
	filters UsageQueryFilters,
	filtered []indexedUsageInput,
	barCount int,
	repoSlots map[string]int,
) []apiv3.UsageRhythmBar {
	perBar := make([][]apiv3.UsageMeasureTotals, barCount)
	perBarGroup := make([]map[string][]apiv3.UsageMeasureTotals, barCount)
	for _, entry := range filtered {
		gKey := usageGroupIdentity(entry.in, filters.GroupBy, repoSlots).Key
		for _, s := range entry.in.Samples {
			b := int(s.Bar)
			if b < 0 || b >= barCount {
				continue
			}
			m := sampleToMeasureTotals(s)
			perBar[b] = append(perBar[b], m)
			if perBarGroup[b] == nil {
				perBarGroup[b] = make(map[string][]apiv3.UsageMeasureTotals)
			}
			perBarGroup[b][gKey] = append(perBarGroup[b][gKey], m)
		}
	}

	bars := make([]apiv3.UsageRhythmBar, barCount)
	for b := 0; b < barCount; b++ {
		start := filters.Since.Add(time.Duration(b) * win.Step)
		end := sliceBarEnd(filters.Since, filters.Until, win.Step, b)
		bar := apiv3.UsageRhythmBar{
			Bar:      b,
			Start:    start.UTC().Format(time.RFC3339Nano),
			End:      end.UTC().Format(time.RFC3339Nano),
			Measures: SumUsageMeasures(perBar[b]),
		}
		if len(perBarGroup[b]) > 0 {
			groups := make([]apiv3.UsageRhythmBarGroup, 0, len(perBarGroup[b]))
			for k, list := range perBarGroup[b] {
				groups = append(groups, apiv3.UsageRhythmBarGroup{
					Key:      k,
					Measures: SumUsageMeasures(list),
				})
			}
			sort.Slice(groups, func(i, j int) bool {
				return compareMeasureSort(groups[i].Measures, groups[j].Measures, filters.Metric, 0, 0, groups[i].Key, groups[j].Key)
			})
			bar.ByGroup = groups
		}
		bars[b] = bar
	}
	return bars
}

func resolveSliceBarBounds(since time.Time, step time.Duration, barCount int, sliceFrom, sliceTo time.Time) (int, int) {
	if step <= 0 || barCount <= 1 {
		return 0, 0
	}
	startBar := int(math.Floor(sliceFrom.Sub(since).Seconds() / step.Seconds()))
	if startBar < 0 {
		startBar = 0
	}
	if startBar >= barCount {
		startBar = barCount - 1
	}
	endBar := int(math.Floor(sliceTo.Add(-time.Nanosecond).Sub(since).Seconds() / step.Seconds()))
	if endBar < startBar {
		endBar = startBar
	}
	if endBar >= barCount {
		endBar = barCount - 1
	}
	return startBar, endBar
}

func sliceBarEnd(since, until time.Time, step time.Duration, bar int) time.Time {
	end := since.Add(time.Duration(bar+1) * step)
	if until.After(since) && end.After(until) {
		return until
	}
	return end
}

func buildUsageAPISessionItem(in UsageScreenSessionInput, m apiv3.UsageMeasureTotals, costMinutes []UsageCostMinute) apiv3.UsageSessionItem {
	return apiv3.UsageSessionItem{
		ID:               in.ID,
		Code:             strPtrNonEmpty(in.Code),
		Role:             strPtrNonEmpty(in.Role),
		Agent:            in.Agent,
		Tool:             in.Tool,
		Machine:          in.Machine,
		Repository:       in.Repository,
		Model:            in.Model,
		Reasoning:        strPtrNonEmpty(in.Reasoning),
		Level:            in.Level,
		ToolAccountID:    in.ToolAccountID,
		Provider:         in.Provider,
		AccountLabel:     strPtrNonEmpty(in.AccountLabel),
		BillingTier:      in.BillingTier,
		Launcher:         in.Launcher,
		ThreadID:         in.ThreadID,
		ThreadSubject:    in.ThreadSubject,
		ContextUsed:      in.ContextUsed,
		ContextMax:       in.ContextMax,
		ContextNature:    in.ContextNature,
		Open:             in.Open,
		StartedAt:        in.StartedAt.UTC().Format(time.RFC3339Nano),
		EndedAt:          timePtrRFC3339(in.EndedAt),
		Measures:         m,
		EstimatedCostUSD: computeMeasureTotalsCostUSD(in.Tool, in.Provider, in.Model, in.BillingTier, m, costMinutes),
	}
}

func sortActiveSessions(sessions []UsageScreenSession) []int {
	order := make([]int, len(sessions))
	for i := range sessions {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := sessions[order[i]].Item, sessions[order[j]].Item
		if a.Open != b.Open {
			return a.Open
		}
		tokA := measureTotalTokens(a.Measures)
		tokB := measureTotalTokens(b.Measures)
		if tokA != tokB {
			return tokA > tokB
		}
		return a.ID < b.ID
	})
	return order
}

func measureTotalTokens(m apiv3.UsageMeasureTotals) int64 {
	var total int64
	for _, ptr := range []*int64{m.Input, m.Output, m.CacheRead, m.CacheWrite} {
		if ptr != nil {
			total += *ptr
		}
	}
	return total
}

func buildUsageCompare(
	groupBy apiv3.UsageGroupBy,
	metric apiv3.UsageMetric,
	inputs []UsageScreenSessionInput,
	measures []apiv3.UsageMeasureTotals,
	repoSlots map[string]int,
) apiv3.UsageCompare {
	type acc struct {
		meta     usageGroupMeta
		sessions int
		measures []apiv3.UsageMeasureTotals
	}
	byKey := make(map[string]*acc)
	for i, in := range inputs {
		meta := usageGroupIdentity(in, groupBy, repoSlots)
		a, ok := byKey[meta.Key]
		if !ok {
			a = &acc{meta: meta}
			byKey[meta.Key] = a
		}
		a.sessions++
		a.measures = append(a.measures, measures[i])
	}

	total := SumUsageMeasures(measures)
	totalVal, totalPartial := UsageMeasureValue(total, metric)

	rows := make([]apiv3.UsageCompareRow, 0, len(byKey))
	for _, a := range byKey {
		rowMeasures := SumUsageMeasures(a.measures)
		var sharePct *float64
		rowVal, _ := UsageMeasureValue(rowMeasures, metric)
		if !totalPartial && totalVal != nil && *totalVal > 0 && rowVal != nil {
			pct := math.Round((float64(*rowVal)*100.0/float64(*totalVal))*10) / 10
			sharePct = &pct
		}
		rows = append(rows, apiv3.UsageCompareRow{
			Key:           a.meta.Key,
			Label:         a.meta.Label,
			BillingTier:   a.meta.BillingTier,
			ToolAccountID: a.meta.ToolAccountID,
			Color:         a.meta.Color,
			Sessions:      a.sessions,
			Measures:      rowMeasures,
			SharePct:      sharePct,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		return compareMeasureSort(rows[i].Measures, rows[j].Measures, metric, rows[i].Sessions, rows[j].Sessions, rows[i].Key, rows[j].Key)
	})

	return apiv3.UsageCompare{
		GroupBy:  groupBy,
		Sessions: len(inputs),
		Total:    total,
		Rows:     rows,
	}
}

func compareMeasureSort(a, b apiv3.UsageMeasureTotals, metric apiv3.UsageMetric, sessA, sessB int, keyA, keyB string) bool {
	va, _ := UsageMeasureValue(a, metric)
	vb, _ := UsageMeasureValue(b, metric)
	if (va == nil) != (vb == nil) {
		return va != nil
	}
	if va != nil && *va != *vb {
		return *va > *vb
	}
	ta, tb := measureTotalTokens(a), measureTotalTokens(b)
	if ta != tb {
		return ta > tb
	}
	if sessA != sessB {
		return sessA > sessB
	}
	return keyA < keyB
}

func usageGroupIdentity(in UsageScreenSessionInput, groupBy apiv3.UsageGroupBy, repoSlots map[string]int) usageGroupMeta {
	switch groupBy {
	case apiv3.UsageGroupByLevel:
		return usageSimpleGroupMeta(ptrStrOrEmpty(in.Level), "unknown")
	case apiv3.UsageGroupByBillingTier:
		meta := usageSimpleGroupMeta(ptrStrOrEmpty(in.BillingTier), "unknown")
		meta.BillingTier = in.BillingTier
		return meta
	case apiv3.UsageGroupByTool:
		return usageSimpleGroupMeta(strings.ToLower(in.Tool), "?")
	case apiv3.UsageGroupByAccount:
		return usageAccountGroupMeta(in)
	case apiv3.UsageGroupByModel:
		return usageModelGroupMeta(in)
	case apiv3.UsageGroupByProject:
		return usageProjectGroupMeta(in, repoSlots)
	case apiv3.UsageGroupByThread:
		return usageThreadGroupMeta(in)
	case apiv3.UsageGroupBySession:
		return usageSessionGroupMeta(in)
	default:
		return usageGroupMeta{Key: "unknown", Label: "unknown"}
	}
}

func ptrStrOrEmpty[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

func usageSimpleGroupMeta(raw, fallback string) usageGroupMeta {
	k := strings.TrimSpace(raw)
	if k == "" {
		k = fallback
	}
	return usageGroupMeta{Key: k, Label: k}
}

func usageAccountGroupMeta(in UsageScreenSessionInput) usageGroupMeta {
	if in.ToolAccountID != nil && *in.ToolAccountID > 0 {
		lbl := firstNonEmptyTrimmed(in.AccountLabel, in.Provider, fmt.Sprintf("account #%d", *in.ToolAccountID))
		return usageGroupMeta{
			Key:           strconv.FormatInt(*in.ToolAccountID, 10),
			Label:         lbl,
			BillingTier:   in.BillingTier,
			ToolAccountID: in.ToolAccountID,
		}
	}
	prov := strings.TrimSpace(in.Provider)
	if prov == "" {
		return usageGroupMeta{Key: "unassigned", Label: "unassigned", BillingTier: in.BillingTier}
	}
	return usageGroupMeta{Key: "provider:" + prov, Label: prov, BillingTier: in.BillingTier}
}

func usageModelGroupMeta(in UsageScreenSessionInput) usageGroupMeta {
	base := "?"
	if in.Model != nil && strings.TrimSpace(*in.Model) != "" {
		base = firstNonEmptyTrimmed(BaseModelID(*in.Model), *in.Model)
	}
	r := strings.TrimSpace(in.Reasoning)
	if r == "" {
		return usageGroupMeta{Key: base, Label: base}
	}
	return usageGroupMeta{Key: base + ":" + r, Label: base + " (" + r + ")"}
}

func usageProjectGroupMeta(in UsageScreenSessionInput, repoSlots map[string]int) usageGroupMeta {
	k := firstNonEmptyTrimmed(in.Repository, "?")
	var colorPtr *int
	if slot, ok := repoSlots[k]; ok {
		s := slot
		colorPtr = &s
	}
	return usageGroupMeta{Key: k, Label: k, Color: colorPtr}
}

func usageThreadGroupMeta(in UsageScreenSessionInput) usageGroupMeta {
	if in.ThreadID == nil || *in.ThreadID <= 0 {
		return usageGroupMeta{Key: "none", Label: "none"}
	}
	lbl := fmt.Sprintf("thread %d", *in.ThreadID)
	if in.ThreadSubject != nil && strings.TrimSpace(*in.ThreadSubject) != "" {
		lbl = strings.TrimSpace(*in.ThreadSubject)
	}
	return usageGroupMeta{Key: strconv.FormatInt(*in.ThreadID, 10), Label: lbl}
}

func usageSessionGroupMeta(in UsageScreenSessionInput) usageGroupMeta {
	lbl := firstNonEmptyTrimmed(in.Role, in.Agent, fmt.Sprintf("session #%d", in.ID))
	if code := strings.TrimSpace(in.Code); code != "" {
		lbl += " #" + code
	}
	return usageGroupMeta{
		Key:           strconv.FormatInt(in.ID, 10),
		Label:         lbl,
		BillingTier:   in.BillingTier,
		ToolAccountID: in.ToolAccountID,
	}
}

func firstNonEmptyTrimmed(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func strPtrNonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func timePtrRFC3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339Nano)
	return &v
}
