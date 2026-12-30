package operations

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const unknownMeasureLabel = "unknown"

// usageCmd implements `odea usage`, consuming the same server endpoints and
// shared/apiv3 contracts as the web Usage screen.
func (g *Operations) usageCmd(a A, _ *string) (Output, error) {
	now := time.Now().UTC()
	if a.Bool("subscriptions") {
		if a.Has("usage_session") || a.Bool("minutes") {
			return Output{}, usage("--subscriptions cannot be combined with --usage-session or --minutes", "odea help usage")
		}
		return g.usageSubscriptionsCmd()
	}
	if a.Has("usage_session") {
		return g.usageSessionCmd(a, now)
	}
	if a.Bool("minutes") {
		return Output{}, usage("--minutes requires --usage-session <id>", "odea help usage")
	}

	params, err := buildUsageQueryParams(a, now)
	if err != nil {
		return Output{}, err
	}
	payload, raw, err := answeredRuntime[apiv3.UsageResponse](g, "GET", "/api/v3/usage"+Q(params...), nil)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: renderUsageText(&payload, a.Bool("handoffs")),
		Raw:  raw,
	}, nil
}

func (g *Operations) usageSubscriptionsCmd() (Output, error) {
	payload, raw, err := answeredRuntime[apiv3.UsageSubscriptionsResponse](g, "GET", "/api/v3/usage/subscriptions", nil)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: renderUsageSubscriptionsText(&payload),
		Raw:  raw,
	}, nil
}

func renderUsageSubscriptionsText(payload *apiv3.UsageSubscriptionsResponse) string {
	if len(payload.Subscriptions) == 0 {
		return "No subscriptions."
	}
	var builder strings.Builder
	for i, sub := range payload.Subscriptions {
		if i > 0 {
			builder.WriteString("\n")
		}
		appendUsageSubscriptionText(&builder, sub)
	}
	return strings.TrimRight(builder.String(), "\n")
}

func appendUsageSubscriptionText(builder *strings.Builder, sub apiv3.UsageSubscriptionItem) {
	avail := string(sub.Availability.Reason)
	if sub.Availability.NextAvailableAt != nil {
		avail += " (until " + *sub.Availability.NextAvailableAt + ")"
	}
	fmt.Fprintf(builder, "%s (%s · %s) — %s\n", sub.Name, sub.Provider, sub.BillingTier, avail)
	for _, win := range sub.Windows {
		outdated := ""
		if win.Outdated {
			outdated = " [outdated]"
		}
		fmt.Fprintf(builder, "  %-10s %-8s used=%-7s left=%-7s resets=%s starts=%s measured=%s%s\n",
			win.Scope,
			win.Window,
			formatSubscriptionShare(win.ShareUsed),
			formatSubscriptionShare(win.ShareLeft),
			formatSubscriptionTimestamp(win.ResetsAt),
			formatSubscriptionTimestamp(win.StartsAt),
			win.MeasuredAt,
			outdated,
		)
	}
	for _, credit := range sub.Credits {
		fmt.Fprintf(builder, "  credit %-10s left=%-7s expires=%s\n",
			credit.QuotaKey, formatSubscriptionShare(credit.ShareLeft), credit.ExpiresAt)
	}
}

func formatSubscriptionShare(val *float64) string {
	if val == nil {
		return unknownMeasureLabel
	}
	return fmt.Sprintf("%.1f%%", *val)
}

func formatSubscriptionTimestamp(val *string) string {
	if val == nil {
		return unknownMeasureLabel
	}
	return *val
}

func (g *Operations) usageSessionCmd(a A, now time.Time) (Output, error) {
	sid, ok := a.Int64("usage_session")
	if !ok || sid <= 0 {
		return Output{}, usage("--usage-session must be a positive integer", "odea help usage")
	}
	params, err := buildUsageTimeRangeParams(a, now)
	if err != nil {
		return Output{}, err
	}
	path := "/api/v3/usage/sessions/" + url.PathEscape(strconv.FormatInt(sid, 10)) + "/minutes" + Q(params...)
	payload, raw, err := answeredRuntime[apiv3.UsageSessionMinutesResponse](g, "GET", path, nil)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: renderUsageSessionText(&payload, a.Bool("minutes")),
		Raw:  raw,
	}, nil
}

func buildUsageTimeRangeParams(a A, now time.Time) ([]Param, error) {
	var params []Param
	if w := strings.TrimSpace(a.String("window")); w != "" {
		win := apiv3.UsageWindowName(strings.ToLower(w))
		if !win.Valid() || win == apiv3.UsageWindowCustom {
			return nil, usage(fmt.Sprintf("unknown window %q (use: 15m, 1h, 5h, 24h, 7d, 30d, 90d, all)", w), "odea help usage")
		}
		params = append(params, Param{"window", string(win)})
	}
	rawFrom := strings.TrimSpace(a.String("from"))
	rawTo := strings.TrimSpace(a.String("to"))
	if (rawFrom == "") != (rawTo == "") {
		return nil, usage("--from and --to must be used together", "odea help usage")
	}
	if rawFrom != "" && rawTo != "" {
		fromT, err := resolveUsageTimeParam(rawFrom, now)
		if err != nil {
			return nil, usage(fmt.Sprintf("invalid --from %q: %v", rawFrom, err), "odea help usage")
		}
		toT, err := resolveUsageTimeParam(rawTo, now)
		if err != nil {
			return nil, usage(fmt.Sprintf("invalid --to %q: %v", rawTo, err), "odea help usage")
		}
		if !fromT.Before(toT) {
			return nil, usage("--from must precede --to", "odea help usage")
		}
		params = append(params,
			Param{"from", fromT.UTC().Format(time.RFC3339)},
			Param{"to", toT.UTC().Format(time.RFC3339)},
		)
	}
	return params, nil
}

func buildUsageQueryParams(a A, now time.Time) ([]Param, error) {
	params, err := buildUsageTimeRangeParams(a, now)
	if err != nil {
		return nil, err
	}
	if rawSlice := strings.TrimSpace(a.String("slice")); rawSlice != "" {
		sf, st, err := parseUsageSliceFlag(rawSlice, now)
		if err != nil {
			return nil, err
		}
		params = append(params,
			Param{"slice_from", sf.UTC().Format(time.RFC3339)},
			Param{"slice_to", st.UTC().Format(time.RFC3339)},
		)
	}
	if rawTier := strings.TrimSpace(a.String("billing_tier")); rawTier != "" {
		if _, err := apiv3.ParseUsageBillingTierFilter(rawTier); err != nil {
			return nil, usage(err.Error(), "odea help usage")
		}
		params = append(params, Param{"billing_tier", strings.ToLower(rawTier)})
	}
	if rawAcc := strings.TrimSpace(a.String("account")); rawAcc != "" {
		id, err := strconv.ParseInt(rawAcc, 10, 64)
		if err != nil || id <= 0 {
			return nil, usage("--account must be a positive integer tool account ID", "odea help usage")
		}
		params = append(params, Param{"tool_account_id", strconv.FormatInt(id, 10)})
	}
	if rawProj := strings.TrimSpace(a.String("project")); rawProj != "" {
		params = append(params, Param{"project", rawProj})
	}
	if rawTool := strings.TrimSpace(a.String("tool")); rawTool != "" {
		params = append(params, Param{"tool", strings.ToLower(rawTool)})
	}
	if rawLevel := strings.TrimSpace(a.String("level")); rawLevel != "" {
		lv := apiv3.CognitiveLevel(strings.ToLower(rawLevel))
		if !lv.Valid() {
			return nil, usage(fmt.Sprintf("unknown level %q (use: basic, standard, advanced, expert, max)", rawLevel), "odea help usage")
		}
		params = append(params, Param{"level", string(lv)})
	}
	if rawMetric := strings.TrimSpace(a.String("metric")); rawMetric != "" {
		m, err := apiv3.ParseUsageMetric(rawMetric)
		if err != nil {
			return nil, usage(err.Error(), "odea help usage")
		}
		params = append(params, Param{"metric", string(m)})
	}
	if rawGroupBy := strings.TrimSpace(a.String("group_by")); rawGroupBy != "" {
		gb, err := apiv3.ParseUsageGroupBy(rawGroupBy)
		if err != nil {
			return nil, usage(err.Error(), "odea help usage")
		}
		params = append(params, Param{"group_by", string(gb)})
	}
	return params, nil
}

func parseUsageSliceFlag(raw string, now time.Time) (time.Time, time.Time, error) {
	parts := strings.Split(raw, "..")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return time.Time{}, time.Time{}, usage("--slice must be formatted as <from>..<to> (e.g. 07:20..09:20)", "odea help usage")
	}
	sf, err := resolveUsageTimeParam(strings.TrimSpace(parts[0]), now)
	if err != nil {
		return time.Time{}, time.Time{}, usage(fmt.Sprintf("invalid --slice start %q: %v", parts[0], err), "odea help usage")
	}
	st, err := resolveUsageTimeParam(strings.TrimSpace(parts[1]), now)
	if err != nil {
		return time.Time{}, time.Time{}, usage(fmt.Sprintf("invalid --slice end %q: %v", parts[1], err), "odea help usage")
	}
	if !sf.Before(st) {
		return time.Time{}, time.Time{}, usage("--slice start must precede end", "odea help usage")
	}
	return sf, st, nil
}

func resolveUsageTimeParam(raw string, now time.Time) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if clock, err := time.Parse("15:04", raw); err == nil {
		u := now.UTC()
		return time.Date(u.Year(), u.Month(), u.Day(), clock.Hour(), clock.Minute(), 0, 0, time.UTC), nil
	}
	return time.Time{}, fmt.Errorf("expected RFC3339 or HH:MM UTC")
}

func renderUsageText(p *apiv3.UsageResponse, showHandoffs bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Window: %s (%s -> %s) · %d active sessions\n",
		p.Filter.Window, p.Filter.From, p.Filter.To, p.Compare.Sessions)
	if p.Filter.SliceFrom != nil && p.Filter.SliceTo != nil {
		fmt.Fprintf(&b, "Slice : %s -> %s\n", *p.Filter.SliceFrom, *p.Filter.SliceTo)
	}
	if filterSummary := formatActiveFilters(p.Filter); filterSummary != "" {
		fmt.Fprintf(&b, "Filter: %s\n", filterSummary)
	}
	if p.Headline != nil {
		appendHeadlineText(&b, p.Headline)
	}
	appendMeasureSummary(&b, p.Compare.Total)
	appendRhythmText(&b, p.Filter.Metric, p.Rhythm)
	if p.Subscriptions != nil {
		appendSubscriptionsText(&b, p.Subscriptions)
	}
	appendQuotaEstimatesText(&b, p.QuotaEstimates)
	if showHandoffs && p.Handoffs != nil {
		appendHandoffsText(&b, p.Handoffs)
	}
	appendCompareTable(&b, p.Compare)
	appendNotableSessions(&b, p.Sessions)
	return strings.TrimRight(b.String(), "\n")
}

func formatActiveFilters(f apiv3.UsageFilterState) string {
	var parts []string
	if f.BillingTier != nil {
		parts = append(parts, "billing_tier="+string(*f.BillingTier))
	}
	if f.ToolAccountID != nil {
		parts = append(parts, fmt.Sprintf("account=%d", *f.ToolAccountID))
	}
	if f.Project != nil {
		parts = append(parts, "project="+*f.Project)
	}
	if f.Tool != nil {
		parts = append(parts, "tool="+*f.Tool)
	}
	if f.Level != nil {
		parts = append(parts, "level="+string(*f.Level))
	}
	parts = append(parts, "metric="+string(f.Metric), "group_by="+string(f.GroupBy))
	return strings.Join(parts, " · ")
}

func appendHeadlineText(b *strings.Builder, h *apiv3.UsageHeadline) {
	label := ""
	if h.PrimaryAccountLabel != nil && *h.PrimaryAccountLabel != "" {
		label = " (" + *h.PrimaryAccountLabel + ")"
	}
	fmt.Fprintf(b, "Status: %s%s · %d sessions (24h)\n", h.Case, label, h.Sessions)
}

func appendMeasureSummary(b *strings.Builder, m apiv3.UsageMeasureTotals) {
	fmt.Fprintf(b, "Calls : %s · Fresh input: %s · Cache write: %s · Cache read: %s · Output: %s · Total input: %s\n",
		formatIntPtr(m.Calls, m.CallsPartial),
		formatIntPtr(m.Input, m.InputPartial),
		formatIntPtr(m.CacheWrite, m.CacheWritePartial),
		formatIntPtr(m.CacheRead, m.CacheReadPartial),
		formatIntPtr(m.Output, m.OutputPartial),
		formatIntPtr(m.TotalInput, m.TotalInputPartial),
	)
}

func appendRhythmText(b *strings.Builder, metric apiv3.UsageMetric, r apiv3.UsageRhythm) {
	medVal := formatFloatPtr(medianForMetric(r.Median, metric))
	fmt.Fprintf(b, "Rhythm: %d bars (%ds step) · median of active intervals (%s): %s\n",
		r.BarCount, r.StepS, metric, medVal)
	if r.Slice != nil {
		fmt.Fprintf(b, "Slice totals: %d sessions · calls=%s · input=%s · output=%s\n",
			r.Slice.Sessions,
			formatIntPtr(r.Slice.Measures.Calls, r.Slice.Measures.CallsPartial),
			formatIntPtr(r.Slice.Measures.Input, r.Slice.Measures.InputPartial),
			formatIntPtr(r.Slice.Measures.Output, r.Slice.Measures.OutputPartial),
		)
	}
}

func appendSubscriptionsText(b *strings.Builder, sub *apiv3.UsageSubscriptionsSummary) {
	if len(sub.Paid) == 0 && len(sub.Free) == 0 && len(sub.Local) == 0 {
		return
	}
	b.WriteString("\nSUBSCRIPTIONS\n")
	for _, w := range sub.Paid {
		util := unknownMeasureLabel
		if w.Utilization != nil {
			util = fmt.Sprintf("%.1f%%", *w.Utilization)
		}
		fmt.Fprintf(b, "  %-20s %-10s %-8s %7s  verdict=%s\n", w.AccountLabel, w.Scope, w.Window, util, w.Verdict)
	}
	for _, row := range append(append([]apiv3.UsageAccountActivity{}, sub.Free...), sub.Local...) {
		fmt.Fprintf(b, "  %-20s %-10s sess24h=%d  calls24h=%s  sess7d=%d\n",
			row.AccountLabel, row.BillingTier, row.Sessions24h, formatIntPtr(row.Calls24h, false), row.Sessions7d)
	}
}

// appendQuotaEstimatesText prints each paid quota estimate. A share is never
// shown without its margin and its measure count: when the server could not
// compute a margin (too few measures), the line says "margin unknown".
func appendQuotaEstimatesText(b *strings.Builder, ests []apiv3.UsagePaidQuotaEstimate) {
	if len(ests) == 0 {
		return
	}
	b.WriteString("\nQUOTA ESTIMATES\n")
	for _, e := range ests {
		fmt.Fprintf(b, "  %-20s %-10s %-8s %s  (measures=%d, status=%s)", e.AccountLabel, e.Scope, e.Window,
			formatQuotaShare(e.EstimatedSharePct, e.ErrorMarginPct), e.MeasureCount, e.Status)
		if e.UnpricedShare > 0 || e.UnsplitShare > 0 {
			fmt.Fprintf(b, "  unpriced=%.0f%% unsplit=%.0f%%", e.UnpricedShare*100, e.UnsplitShare*100)
		}
		b.WriteString("\n")
	}
}

func formatQuotaShare(share, margin *float64) string {
	if share == nil {
		return "share unknown"
	}
	if margin == nil {
		return fmt.Sprintf("share ~%.1f pts, margin unknown", *share)
	}
	return fmt.Sprintf("share ~%.1f pts +/- %.1f", *share, *margin)
}

func appendHandoffsText(b *strings.Builder, h *apiv3.UsageHandoffsSummary) {
	fmt.Fprintf(b, "\nHANDOFFS (%s -> %s): %d/%d succeeded · median=%s\n",
		h.Since, h.Until, h.Succeeded, h.Succeeded+h.Failed, formatDurationPtr(h.MedianDurationS))
	for _, c := range h.ByCause {
		fmt.Fprintf(b, "  %-8s ok=%d  failed=%d  median=%s\n",
			c.Cause, c.Succeeded, c.Failed, formatDurationPtr(c.MedianDurationS))
	}
	fmt.Fprintf(b, "SLEEP/WAKE (separate): hibernated=%d · woken=%d · wake_failed=%d · closed=%d\n",
		h.Sleep.Hibernated, h.Sleep.Woken, h.Sleep.WakeFailed, h.Sleep.Closed)
}

func appendCompareTable(b *strings.Builder, cmp apiv3.UsageCompare) {
	if len(cmp.Rows) == 0 {
		return
	}
	fmt.Fprintf(b, "\nCOMPARE (%s)\n", cmp.GroupBy)
	fmt.Fprintf(b, "%-24s %-7s %5s %10s %10s %12s %12s %10s %7s\n",
		"GROUP", "TIER", "SESS", "CALLS", "INPUT", "CACHE WRITE", "CACHE READ", "OUTPUT", "SHARE")
	for _, r := range cmp.Rows {
		tier := "-"
		if r.BillingTier != nil {
			tier = string(*r.BillingTier)
		}
		share := unknownMeasureLabel
		if r.SharePct != nil {
			share = fmt.Sprintf("%.1f%%", *r.SharePct)
		}
		fmt.Fprintf(b, "%-24s %-7s %5d %10s %10s %12s %12s %10s %7s\n",
			truncateCol(r.Label, 24),
			tier,
			r.Sessions,
			formatIntPtr(r.Measures.Calls, r.Measures.CallsPartial),
			formatIntPtr(r.Measures.Input, r.Measures.InputPartial),
			formatIntPtr(r.Measures.CacheWrite, r.Measures.CacheWritePartial),
			formatIntPtr(r.Measures.CacheRead, r.Measures.CacheReadPartial),
			formatIntPtr(r.Measures.Output, r.Measures.OutputPartial),
			share,
		)
	}
}

func appendNotableSessions(b *strings.Builder, sessions []apiv3.UsageSessionItem) {
	if len(sessions) == 0 {
		return
	}
	b.WriteString("\nSESSIONS\n")
	for _, sess := range sessions {
		role := "session"
		if sess.Role != nil && strings.TrimSpace(*sess.Role) != "" {
			role = *sess.Role
		}
		thread := "no thread"
		if sess.ThreadID != nil {
			thread = fmt.Sprintf("thread #%d", *sess.ThreadID)
			if sess.ThreadSubject != nil && *sess.ThreadSubject != "" {
				thread += fmt.Sprintf(" %q", truncateCol(*sess.ThreadSubject, 36))
			}
		}
		tier := unknownMeasureLabel
		if sess.BillingTier != nil {
			tier = string(*sess.BillingTier)
		}
		fmt.Fprintf(b, "  #%d · %s · %s · %s · %s · calls=%s · input=%s · output=%s\n",
			sess.ID, role, thread, sess.Tool, tier,
			formatIntPtr(sess.Measures.Calls, sess.Measures.CallsPartial),
			formatIntPtr(sess.Measures.Input, sess.Measures.InputPartial),
			formatIntPtr(sess.Measures.Output, sess.Measures.OutputPartial),
		)
	}
}

func renderUsageSessionText(p *apiv3.UsageSessionMinutesResponse, showMinutes bool) string {
	var b strings.Builder
	role := "session"
	if p.Role != nil && *p.Role != "" {
		role = *p.Role
	}
	thread := "no thread"
	if p.ThreadID != nil {
		thread = fmt.Sprintf("thread #%d", *p.ThreadID)
	}
	tier := unknownMeasureLabel
	if p.BillingTier != nil {
		tier = string(*p.BillingTier)
	}
	fmt.Fprintf(&b, "Session #%d · %s · %s · %s · %s\n", p.SessionID, role, thread, p.Tool, tier)
	fmt.Fprintf(&b, "Window: %s -> %s\n", p.From, p.To)
	appendMeasureSummary(&b, p.Totals)
	if len(p.Lineage) > 0 {
		b.WriteString("Lineage: ")
		parts := make([]string, 0, len(p.Lineage))
		for _, step := range p.Lineage {
			parts = append(parts, fmt.Sprintf("#%d", step.SessionID))
		}
		b.WriteString(strings.Join(parts, " -> ") + "\n")
	}
	if showMinutes && len(p.Minutes) > 0 {
		fmt.Fprintf(&b, "\n%-20s %8s %10s %12s %12s %10s %7s\n",
			"MINUTE", "CALLS", "INPUT", "CACHE WRITE", "CACHE READ", "OUTPUT", "HIT %")
		for _, m := range p.Minutes {
			hit := unknownMeasureLabel
			if m.HitRatePct != nil {
				hit = fmt.Sprintf("%.1f%%", *m.HitRatePct)
			}
			fmt.Fprintf(&b, "%-20s %8s %10s %12s %12s %10s %7s\n",
				m.Minute,
				formatIntPtr(m.Measures.Calls, m.Measures.CallsPartial),
				formatIntPtr(m.Measures.Input, m.Measures.InputPartial),
				formatIntPtr(m.Measures.CacheWrite, m.Measures.CacheWritePartial),
				formatIntPtr(m.Measures.CacheRead, m.Measures.CacheReadPartial),
				formatIntPtr(m.Measures.Output, m.Measures.OutputPartial),
				hit,
			)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func medianForMetric(med apiv3.UsageMeasureMedians, metric apiv3.UsageMetric) *float64 {
	switch metric {
	case apiv3.UsageMetricCalls:
		return med.Calls
	case apiv3.UsageMetricInput:
		return med.Input
	case apiv3.UsageMetricCacheWrite:
		return med.CacheWrite
	case apiv3.UsageMetricCacheRead:
		return med.CacheRead
	case apiv3.UsageMetricOutput:
		return med.Output
	default:
		return med.Calls
	}
}

func formatIntPtr(v *int64, partial bool) string {
	if v == nil {
		return unknownMeasureLabel
	}
	s := strconv.FormatInt(*v, 10)
	if partial {
		return s + "*"
	}
	return s
}

func formatFloatPtr(v *float64) string {
	if v == nil {
		return unknownMeasureLabel
	}
	if *v == float64(int64(*v)) {
		return strconv.FormatInt(int64(*v), 10)
	}
	return fmt.Sprintf("%.1f", *v)
}

func formatDurationPtr(v *int64) string {
	if v == nil {
		return unknownMeasureLabel
	}
	return fmt.Sprintf("%ds", *v)
}

func truncateCol(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
