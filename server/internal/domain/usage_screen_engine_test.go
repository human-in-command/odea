package domain

import (
	"math"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func i64p(v int64) *int64                          { return &v }
func tierp(v apiv3.BillingTier) *apiv3.BillingTier { return &v }
func lvlp(v apiv3.CognitiveLevel) *apiv3.CognitiveLevel {
	return &v
}
func strp(v string) *string { return &v }

func TestSumUsageMeasuresPreservesUnknownAndPartial(t *testing.T) {
	t.Parallel()

	// Unreported tool (nil cache_write, nil calls) + reported tool.
	unreported := NewUsageMeasureTotals(400, 80, 900, 0, false, 0, false)
	if unreported.CacheWrite != nil || unreported.CacheWritePartial {
		t.Fatalf("unreported cache_write = (%v, %v), want (nil, false)", unreported.CacheWrite, unreported.CacheWritePartial)
	}
	if unreported.Calls != nil || unreported.CallsPartial {
		t.Fatalf("unreported calls = (%v, %v), want (nil, false)", unreported.Calls, unreported.CallsPartial)
	}
	if unreported.TotalInput != nil || !unreported.TotalInputPartial {
		t.Fatalf("unreported total_input = (%v, %v), want (nil, true)", unreported.TotalInput, unreported.TotalInputPartial)
	}

	reported := NewUsageMeasureTotals(100, 50, 1000, 200, true, 10, true)
	if reported.TotalInput == nil || *reported.TotalInput != 300 || reported.TotalInputPartial {
		t.Fatalf("reported total_input = (%v, %v), want (300, false)", reported.TotalInput, reported.TotalInputPartial)
	}

	mixed := SumUsageMeasures([]apiv3.UsageMeasureTotals{unreported, reported})
	if mixed.Input == nil || *mixed.Input != 500 || mixed.InputPartial {
		t.Fatalf("mixed input = (%v, %v), want (500, false)", mixed.Input, mixed.InputPartial)
	}
	if mixed.CacheWrite == nil || *mixed.CacheWrite != 200 || !mixed.CacheWritePartial {
		t.Fatalf("mixed cache_write = (%v, %v), want (200, true)", mixed.CacheWrite, mixed.CacheWritePartial)
	}
	if mixed.Calls == nil || *mixed.Calls != 10 || !mixed.CallsPartial {
		t.Fatalf("mixed calls = (%v, %v), want (10, true)", mixed.Calls, mixed.CallsPartial)
	}
	if mixed.TotalInput == nil || *mixed.TotalInput != 300 || !mixed.TotalInputPartial {
		t.Fatalf("mixed total_input = (%v, %v), want (300, true)", mixed.TotalInput, mixed.TotalInputPartial)
	}

	// Only unreported sources -> stays nil.
	onlyUnknown := SumUsageMeasures([]apiv3.UsageMeasureTotals{unreported, unreported})
	if onlyUnknown.CacheWrite != nil || onlyUnknown.CacheWritePartial {
		t.Fatalf("onlyUnknown cache_write = (%v, %v), want (nil, false)", onlyUnknown.CacheWrite, onlyUnknown.CacheWritePartial)
	}
	if onlyUnknown.Calls != nil || onlyUnknown.CallsPartial {
		t.Fatalf("onlyUnknown calls = (%v, %v), want (nil, false)", onlyUnknown.Calls, onlyUnknown.CallsPartial)
	}
	if onlyUnknown.TotalInput != nil || !onlyUnknown.TotalInputPartial {
		t.Fatalf("onlyUnknown total_input = (%v, %v), want (nil, true)", onlyUnknown.TotalInput, onlyUnknown.TotalInputPartial)
	}
}

func TestComputeUsageBarMediansSkipsIdleIntervals(t *testing.T) {
	t.Parallel()

	bars := []apiv3.UsageRhythmBar{
		{Bar: 0, Measures: apiv3.UsageMeasureTotals{Calls: i64p(10), Input: i64p(100)}},
		{Bar: 1, Measures: apiv3.UsageMeasureTotals{}},                               // no sample: idle
		{Bar: 2, Measures: apiv3.UsageMeasureTotals{Calls: i64p(0), Input: i64p(0)}}, // zero calls: idle
		{Bar: 3, Measures: apiv3.UsageMeasureTotals{Calls: i64p(30), Input: i64p(300)}},
	}
	med := ComputeUsageBarMedians(bars)
	if med.Calls == nil || *med.Calls != 20.0 {
		t.Fatalf("Calls median = %v, want 20.0 (of [10, 30])", med.Calls)
	}
	if med.Input == nil || *med.Input != 200.0 {
		t.Fatalf("Input median = %v, want 200.0 (of [100, 300])", med.Input)
	}
}

func TestComputeUsageBarMediansActiveMeasuredZeroCountsAsZero(t *testing.T) {
	t.Parallel()

	bars := []apiv3.UsageRhythmBar{
		{Bar: 0, Measures: apiv3.UsageMeasureTotals{Calls: i64p(2), CacheWrite: i64p(0)}},
		{Bar: 1, Measures: apiv3.UsageMeasureTotals{Calls: i64p(4), CacheWrite: i64p(10)}},
	}
	med := ComputeUsageBarMedians(bars)
	if med.CacheWrite == nil || *med.CacheWrite != 5.0 {
		t.Fatalf("CacheWrite median = %v, want 5.0 (of [0, 10])", med.CacheWrite)
	}
}

func TestComputeUsageBarMediansActiveUnknownMeasureIgnored(t *testing.T) {
	t.Parallel()

	bars := []apiv3.UsageRhythmBar{
		{Bar: 0, Measures: apiv3.UsageMeasureTotals{Calls: i64p(2), Input: i64p(100)}},
		{Bar: 1, Measures: apiv3.UsageMeasureTotals{Calls: i64p(4), Input: nil}},
		{Bar: 2, Measures: apiv3.UsageMeasureTotals{Calls: i64p(6), Input: i64p(300)}},
	}
	med := ComputeUsageBarMedians(bars)
	if med.Input == nil || *med.Input != 200.0 {
		t.Fatalf("Input median = %v, want 200.0 (unknown ignored)", med.Input)
	}
	if med.Calls == nil || *med.Calls != 4.0 {
		t.Fatalf("Calls median = %v, want 4.0", med.Calls)
	}
}

func TestComputeUsageBarMediansNoRetainedIntervalIsNil(t *testing.T) {
	t.Parallel()

	bars := []apiv3.UsageRhythmBar{
		{Bar: 0, Measures: apiv3.UsageMeasureTotals{}},
		{Bar: 1, Measures: apiv3.UsageMeasureTotals{Calls: i64p(0)}},
		{Bar: 2, Measures: apiv3.UsageMeasureTotals{Calls: i64p(3)}},
	}
	med := ComputeUsageBarMedians(bars)
	if med.Input != nil || med.CacheWrite != nil || med.CacheRead != nil || med.Output != nil {
		t.Fatalf("unknown measures must have nil medians, got %+v", med)
	}
	if med.Calls == nil || *med.Calls != 3.0 {
		t.Fatalf("Calls median = %v, want 3.0", med.Calls)
	}
	if got := ComputeUsageBarMedians(bars[:2]); got.Calls != nil {
		t.Fatalf("no active interval must give nil Calls median, got %v", got.Calls)
	}
}

func TestBuildUsageScreenFiltersSliceMediansAndCompareInvariant(t *testing.T) {
	t.Parallel()

	win := ParseUsageWindow("1h") // 30 bars of 2 minutes
	since := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	until := since.Add(win.Span)

	accPaid := int64(11)
	accFree := int64(22)
	tid1 := int64(500)
	tid2 := int64(600)

	inputs := []UsageScreenSessionInput{
		{
			ID:                 1,
			Code:               "s1",
			Role:               "Dev A",
			Agent:              "a1",
			Tool:               "claude",
			Machine:            "m1",
			Repository:         "repo-alpha",
			Model:              strp("claude-opus-4-high"),
			Reasoning:          "high",
			Level:              lvlp(apiv3.CognitiveLevelExpert),
			ToolAccountID:      &accPaid,
			Provider:           "anthropic",
			AccountLabel:       "Claude",
			BillingTier:        tierp(apiv3.BillingTierPaid),
			ThreadID:           &tid1,
			ThreadSubject:      strp("Thread Alpha"),
			Open:               true,
			StartedAt:          since.Add(-time.Hour),
			FullWindowMeasures: NewUsageMeasureTotals(300, 90, 3000, 600, true, 6, true),
			Samples: []UsageMinuteSample{
				{Bar: 5, Input: 100, Output: 30, CacheRead: 1000, CacheWrite: 200, CacheWriteReported: true, Requests: 2, RequestsReported: true},
				{Bar: 10, Input: 200, Output: 60, CacheRead: 2000, CacheWrite: 400, CacheWriteReported: true, Requests: 4, RequestsReported: true},
			},
		},
		{
			ID:                 2,
			Code:               "s2",
			Role:               "Dev B",
			Agent:              "a2",
			Tool:               "gemini",
			Machine:            "m1",
			Repository:         "repo-alpha",
			Model:              strp("gemini-4-hydrogen-high"),
			Reasoning:          "high",
			Level:              lvlp(apiv3.CognitiveLevelAdvanced),
			ToolAccountID:      &accFree,
			Provider:           "google",
			AccountLabel:       "FreePool",
			BillingTier:        tierp(apiv3.BillingTierFree),
			ThreadID:           &tid2,
			ThreadSubject:      strp("Thread Beta"),
			Open:               false,
			StartedAt:          since.Add(10 * time.Minute),
			FullWindowMeasures: NewUsageMeasureTotals(500, 120, 4000, 0, false, 0, false),
			Samples: []UsageMinuteSample{
				{Bar: 10, Input: 400, Output: 100, CacheRead: 3500, CacheWriteReported: false, RequestsReported: false},
				{Bar: 20, Input: 100, Output: 20, CacheRead: 500, CacheWriteReported: false, RequestsReported: false},
			},
		},
		{
			ID:                 3,
			Code:               "s3",
			Role:               "Reviewer",
			Agent:              "a3",
			Tool:               "claude",
			Machine:            "m2",
			Repository:         "repo-beta",
			Model:              strp("claude-sonnet-4"),
			Level:              lvlp(apiv3.CognitiveLevelStandard),
			ToolAccountID:      &accPaid,
			Provider:           "anthropic",
			AccountLabel:       "Claude",
			BillingTier:        tierp(apiv3.BillingTierPaid),
			Open:               false,
			StartedAt:          since.Add(2 * time.Minute),
			FullWindowMeasures: NewUsageMeasureTotals(150, 40, 800, 50, true, 3, true),
			Samples: []UsageMinuteSample{
				{Bar: 2, Input: 150, Output: 40, CacheRead: 800, CacheWrite: 50, CacheWriteReported: true, Requests: 3, RequestsReported: true},
			},
		},
	}

	repoSlots := map[string]int{"repo-alpha": 2, "repo-beta": 5}

	// Slice over bars [10..12] (20m..26m) -> hits session 1 (bar 10) and session 2 (bar 10), excludes session 3 (bar 2).
	sliceFrom := since.Add(20 * time.Minute)
	sliceTo := since.Add(26 * time.Minute)

	for _, groupBy := range apiv3.AllUsageGroupBys() {
		res := BuildUsageScreen(win, UsageQueryFilters{
			Window:    apiv3.UsageWindow1h,
			Since:     since,
			Until:     until,
			SliceFrom: &sliceFrom,
			SliceTo:   &sliceTo,
			Metric:    apiv3.UsageMetricInput,
			GroupBy:   groupBy,
		}, inputs, repoSlots)

		if len(res.Sessions) != 2 {
			t.Fatalf("group_by=%s: expected 2 active sessions in slice, got %d", groupBy, len(res.Sessions))
		}
		if res.Compare.Sessions != len(res.Sessions) {
			t.Fatalf("group_by=%s: Compare.Sessions=%d != len(Sessions)=%d", groupBy, res.Compare.Sessions, len(res.Sessions))
		}
		if res.Rhythm.Slice == nil || res.Rhythm.Slice.StartBar != 10 || res.Rhythm.Slice.EndBar != 12 {
			t.Fatalf("group_by=%s: unexpected Rhythm.Slice: %+v", groupBy, res.Rhythm.Slice)
		}

		var sessMeasures []apiv3.UsageMeasureTotals
		for _, s := range res.Sessions {
			sessMeasures = append(sessMeasures, s.Item.Measures)
		}
		sumSess := SumUsageMeasures(sessMeasures)
		if !measuresEqual(sumSess, res.Compare.Total) {
			t.Fatalf("group_by=%s: sum(sessions)=%+v != Compare.Total=%+v", groupBy, sumSess, res.Compare.Total)
		}
		if !measuresEqual(res.Rhythm.Slice.Measures, res.Compare.Total) {
			t.Fatalf("group_by=%s: Rhythm.Slice.Measures=%+v != Compare.Total=%+v", groupBy, res.Rhythm.Slice.Measures, res.Compare.Total)
		}
		// Compare.Total input = 200 (s1 bar 10) + 400 (s2 bar 10) = 600.
		if res.Compare.Total.Input == nil || *res.Compare.Total.Input != 600 {
			t.Fatalf("group_by=%s: Compare.Total.Input = %v, want 600", groupBy, res.Compare.Total.Input)
		}
		// CacheWrite is mixed (s1 reported 400, s2 unreported) -> 400 with partial=true.
		if res.Compare.Total.CacheWrite == nil || *res.Compare.Total.CacheWrite != 400 || !res.Compare.Total.CacheWritePartial {
			t.Fatalf("group_by=%s: Compare.Total.CacheWrite = (%v, %v), want (400, true)", groupBy, res.Compare.Total.CacheWrite, res.Compare.Total.CacheWritePartial)
		}
		// Calls is mixed (s1 reported 4, s2 unreported) -> 4 with partial=true.
		if res.Compare.Total.Calls == nil || *res.Compare.Total.Calls != 4 || !res.Compare.Total.CallsPartial {
			t.Fatalf("group_by=%s: Compare.Total.Calls = (%v, %v), want (4, true)", groupBy, res.Compare.Total.Calls, res.Compare.Total.CallsPartial)
		}

		// Also verify sum(Compare.Rows) == Compare.Total.
		var rowMeasures []apiv3.UsageMeasureTotals
		rowSess := 0
		for _, r := range res.Compare.Rows {
			rowMeasures = append(rowMeasures, r.Measures)
			rowSess += r.Sessions
		}
		if rowSess != res.Compare.Sessions {
			t.Fatalf("group_by=%s: sum(row.Sessions)=%d != Compare.Sessions=%d", groupBy, rowSess, res.Compare.Sessions)
		}
		if sumRows := SumUsageMeasures(rowMeasures); !measuresEqual(sumRows, res.Compare.Total) {
			t.Fatalf("group_by=%s: sum(rows)=%+v != Compare.Total=%+v", groupBy, sumRows, res.Compare.Total)
		}
	}

	// Filter by billing_tier=paid & project=repo-alpha -> only session 1.
	paidRes := BuildUsageScreen(win, UsageQueryFilters{
		Window:      apiv3.UsageWindow1h,
		Since:       since,
		Until:       until,
		BillingTier: tierp(apiv3.BillingTierPaid),
		Project:     strp("repo-alpha"),
		Metric:      apiv3.UsageMetricCalls,
		GroupBy:     apiv3.UsageGroupByAccount,
	}, inputs, repoSlots)
	if len(paidRes.Sessions) != 1 || paidRes.Sessions[0].Item.ID != 1 {
		t.Fatalf("filtered sessions = %+v, want [session 1]", paidRes.Sessions)
	}
	if paidRes.Compare.Total.Calls == nil || *paidRes.Compare.Total.Calls != 6 || paidRes.Compare.Total.CallsPartial {
		t.Fatalf("filtered calls = (%v, %v), want (6, false)", paidRes.Compare.Total.Calls, paidRes.Compare.Total.CallsPartial)
	}
	if len(paidRes.Compare.Rows) != 1 || paidRes.Compare.Rows[0].SharePct == nil || *paidRes.Compare.Rows[0].SharePct != 100.0 {
		t.Fatalf("filtered compare rows = %+v, want single row with 100.0%%", paidRes.Compare.Rows)
	}
}

func TestUsageSessionVisibleToActorEnforcesSpaceIsolation(t *testing.T) {
	t.Parallel()

	op := Actor{Kind: ActorOperator, UserID: 1}
	sess := Actor{Kind: ActorSession, UserID: 1, SessionID: 42}

	workSpace := SpaceSet{Keys: []string{"work"}}
	personalSpace := SpaceSet{Keys: []string{"personal"}}
	allSpace := SpaceSet{AllSpaces: true}
	unclassified := SpaceSet{}

	if !UsageSessionVisibleToActor(op, SpaceSet{}, true, personalSpace, SpaceKeyAll) {
		t.Fatal("operator with context=all must see personal space")
	}
	if UsageSessionVisibleToActor(op, SpaceSet{}, true, personalSpace, "work") {
		t.Fatal("operator with context=work must not see personal space")
	}
	if UsageSessionVisibleToActor(sess, workSpace, true, personalSpace, SpaceKeyAll) {
		t.Fatal("work-scoped agent session must NOT see personal-space session even with context=all")
	}
	if UsageSessionVisibleToActor(sess, workSpace, true, personalSpace, "personal") {
		t.Fatal("work-scoped agent session must NOT see personal-space session even when requesting context=personal")
	}
	if !UsageSessionVisibleToActor(sess, workSpace, true, workSpace, SpaceKeyAll) {
		t.Fatal("work-scoped agent session must see work-space session")
	}
	if !UsageSessionVisibleToActor(sess, workSpace, true, allSpace, SpaceKeyAll) {
		t.Fatal("work-scoped agent session must see all-spaces session")
	}
	if !UsageSessionVisibleToActor(sess, workSpace, true, unclassified, SpaceKeyAll) {
		t.Fatal("work-scoped agent session must see unclassified session like owner under work filter")
	}
	if !UsageSessionVisibleToActor(sess, unclassified, true, personalSpace, SpaceKeyAll) {
		t.Fatal("unclassified agent session follows contextMode like owner")
	}
	if UsageSessionVisibleToActor(sess, SpaceSet{}, false, unclassified, SpaceKeyAll) {
		t.Fatal("agent session with unknown caller spaces must fail closed")
	}
	if !UsageSessionVisibleToActor(sess, allSpace, true, personalSpace, SpaceKeyAll) {
		t.Fatal("AllSpaces agent session must see personal-space session under context=all")
	}
	if UsageSessionVisibleToActor(sess, SpaceSet{Keys: []string{"???"}}, true, personalSpace, SpaceKeyAll) {
		t.Fatal("agent session whose space keys are all invalid must not see everything")
	}
	if !UsageSessionVisibleToActor(op, SpaceSet{}, false, personalSpace, SpaceKeyAll) {
		t.Fatal("operator visibility must not depend on caller space lookup")
	}
}

func measuresEqual(a, b apiv3.UsageMeasureTotals) bool {
	eqPtr := func(x, y *int64) bool {
		if (x == nil) != (y == nil) {
			return false
		}
		return x == nil || *x == *y
	}
	return eqPtr(a.Calls, b.Calls) && a.CallsPartial == b.CallsPartial &&
		eqPtr(a.Input, b.Input) && a.InputPartial == b.InputPartial &&
		eqPtr(a.CacheWrite, b.CacheWrite) && a.CacheWritePartial == b.CacheWritePartial &&
		eqPtr(a.CacheRead, b.CacheRead) && a.CacheReadPartial == b.CacheReadPartial &&
		eqPtr(a.Output, b.Output) && a.OutputPartial == b.OutputPartial &&
		eqPtr(a.TotalInput, b.TotalInput) && a.TotalInputPartial == b.TotalInputPartial
}

func TestBuildUsageHandoffsByCauseWithSleepApart(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	done := func(d time.Duration) *time.Time { v := since.Add(time.Hour + d); return &v }
	rows := []UsageHandoffInput{
		{Trigger: HandoffTriggerAuto, State: HandoffStateDone, RequestedAt: since.Add(time.Hour), DoneAt: done(60 * time.Second)},
		{Trigger: HandoffTriggerAuto, State: HandoffStateDone, RequestedAt: since.Add(time.Hour), DoneAt: done(120 * time.Second)},
		{Trigger: HandoffTriggerAuto, State: HandoffStateAbandoned, RequestedAt: since.Add(2 * time.Hour)},
		{Trigger: HandoffTriggerManual, State: HandoffStateDone, RequestedAt: since.Add(time.Hour), DoneAt: done(30 * time.Second)},
		{Trigger: HandoffTriggerManual, State: HandoffStateLaunch, RequestedAt: since.Add(3 * time.Hour)},             // open: not counted yet
		{Trigger: HandoffTriggerManual, State: HandoffStateDone, RequestedAt: since.Add(-time.Hour), DoneAt: done(0)}, // before span
		{Trigger: HandoffTriggerHibernate, State: HandoffStateDone, RequestedAt: since.Add(time.Hour)},
		{Trigger: HandoffTriggerHibernate, State: HandoffStateAbandoned, WakeAttempted: true, RequestedAt: since.Add(time.Hour)},
		{Trigger: HandoffTriggerHibernate, State: HandoffStateHibernated, EndMode: "closed", RequestedAt: since.Add(time.Hour)},
	}
	got := BuildUsageHandoffs(rows, since, until)
	if got.Succeeded != 3 || got.Failed != 1 {
		t.Fatalf("totals = %d/%d, want 3 succeeded and 1 failed (sleep excluded)", got.Succeeded, got.Failed)
	}
	if got.MedianDurationS == nil || *got.MedianDurationS != 60 {
		t.Fatalf("median = %v, want 60 (of 30, 60, 120)", got.MedianDurationS)
	}
	if len(got.ByCause) != 2 || got.ByCause[0].Cause != apiv3.UsageHandoffCauseContext || got.ByCause[1].Cause != apiv3.UsageHandoffCauseManual {
		t.Fatalf("by_cause = %+v, want context then manual only (quota is not recorded)", got.ByCause)
	}
	if c := got.ByCause[0]; c.Succeeded != 2 || c.Failed != 1 || c.MedianDurationS == nil || *c.MedianDurationS != 90 {
		t.Fatalf("context = %+v, want 2/1 with median 90", c)
	}
	if s := got.Sleep; s.Hibernated != 3 || s.Woken != 1 || s.WakeFailed != 1 || s.Closed != 1 {
		t.Fatalf("sleep = %+v, want 3 hibernated, 1 woken, 1 wake_failed, 1 closed", s)
	}
	empty := BuildUsageHandoffs(nil, since, until)
	if empty.MedianDurationS != nil || len(empty.ByCause) != 0 || empty.Succeeded != 0 {
		t.Fatalf("empty = %+v, want no rows and a null median", empty)
	}
}

// A session that slept, then was terminated before any wake: closed, not a
// failed wake.
func TestBuildUsageHandoffsSleepEndedAsleepIsClosedNotWakeFailed(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	deposited := since.Add(time.Hour)
	rows := []UsageHandoffInput{
		{Trigger: HandoffTriggerHibernate, State: HandoffStateAbandoned, RequestedAt: since.Add(time.Hour), DepositedAt: &deposited},
	}
	got := BuildUsageHandoffs(rows, since, until)
	if s := got.Sleep; s.Hibernated != 1 || s.WakeFailed != 0 || s.Woken != 0 || s.Closed != 1 {
		t.Fatalf("sleep = %+v, want 1 hibernated, 0 wake_failed, 1 closed", s)
	}
	if got.Failed != 0 || len(got.ByCause) != 0 {
		t.Fatalf("handoffs = failed %d, by_cause %+v, want none: a sleep is not a handoff", got.Failed, got.ByCause)
	}
}

// A wake that was launched and abandoned is a failed wake, whatever its reason.
func TestBuildUsageHandoffsAttemptedWakeAbandonedIsWakeFailed(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	deposited := since.Add(time.Hour)
	rows := []UsageHandoffInput{
		{Trigger: HandoffTriggerHibernate, State: HandoffStateAbandoned, RequestedAt: since.Add(time.Hour), DepositedAt: &deposited, WakeAttempted: true},
	}
	got := BuildUsageHandoffs(rows, since, until)
	if s := got.Sleep; s.Hibernated != 1 || s.WakeFailed != 1 || s.Woken != 0 || s.Closed != 0 {
		t.Fatalf("sleep = %+v, want 1 hibernated, 1 wake_failed, 0 closed", s)
	}
}

// A sleep abandoned before its note was deposited never slept and no wake was
// tried: it is only requested, never a failed wake nor a closed session.
func TestBuildUsageHandoffsSleepWithoutDepositedNoteCountsNowhereElse(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	rows := []UsageHandoffInput{
		{Trigger: HandoffTriggerHibernate, State: HandoffStateAbandoned, RequestedAt: since.Add(time.Hour)},
	}
	got := BuildUsageHandoffs(rows, since, until)
	if s := got.Sleep; s.Hibernated != 1 || s.WakeFailed != 0 || s.Woken != 0 || s.Closed != 0 {
		t.Fatalf("sleep = %+v, want 1 hibernated and nothing else", s)
	}
}

func TestBuildUsageSubscriptionsFreeAndLocalEvenAtZeroCalls(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	last := now.Add(-72 * time.Hour)
	five := int64(5)
	accounts := []UsageAccountInput{
		{ID: 1, Provider: "google", Label: "Free idle", Tier: apiv3.BillingTierFree, LastActivityAt: &last, ActiveSeconds7d: 90},
		{ID: 2, Provider: "ollama", Label: "Local busy", Tier: apiv3.BillingTierLocal, Sessions24h: 2, Calls24h: &five, Sessions7d: 2, Calls7d: &five},
		{ID: 3, Provider: "other", Label: "Free unreported", Tier: apiv3.BillingTierFree, Sessions24h: 1, Sessions7d: 1},
		{ID: 4, Provider: "anthropic", Label: "Paid", Tier: apiv3.BillingTierPaid},
	}
	got := BuildUsageSubscriptions(accounts, nil, nil, now.Add(-24*time.Hour), now)
	if len(got.Free) != 2 || len(got.Local) != 1 || len(got.Paid) != 0 {
		t.Fatalf("free/local/paid = %d/%d/%d, want 2/1/0", len(got.Free), len(got.Local), len(got.Paid))
	}
	idle := got.Free[0]
	if idle.Calls24h == nil || *idle.Calls24h != 0 || idle.CallsMeasure24h != apiv3.MeasureMeasured {
		t.Fatalf("idle account calls = %v (%s), want a measured 0", idle.Calls24h, idle.CallsMeasure24h)
	}
	if idle.LastActivityAt == nil || idle.ActiveSeconds7d != 90 {
		t.Fatalf("idle account activity = %+v, want last activity and 90 s", idle)
	}
	unreported := got.Free[1]
	if unreported.Calls24h != nil || unreported.CallsMeasure24h != apiv3.MeasureNotReported {
		t.Fatalf("unreported account calls = %v (%s), want null not_reported", unreported.Calls24h, unreported.CallsMeasure24h)
	}
	if c := got.Local[0]; c.Calls24h == nil || *c.Calls24h != 5 {
		t.Fatalf("local calls = %v, want 5", c.Calls24h)
	}
}

func TestBuildUsageSubscriptionsPaidWindowOnlyForPaidAccounts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	resets := now.Add(2 * time.Hour)
	accounts := []UsageAccountInput{
		{ID: 4, Provider: "anthropic", Label: "Paid", Tier: apiv3.BillingTierPaid},
		{ID: 1, Provider: "google", Label: "Free", Tier: apiv3.BillingTierFree},
	}
	history := []QuotaHistorySample{
		{ToolAccountID: 4, Scope: "General", Window: "5h", Utilization: 40, ResetsAt: &resets, MeasuredAt: now.Add(-time.Minute)},
		{ToolAccountID: 1, Scope: "general", Window: "5h", Utilization: 10, ResetsAt: &resets, MeasuredAt: now.Add(-time.Minute)},
	}
	got := BuildUsageSubscriptions(accounts, history, nil, now.Add(-24*time.Hour), now)
	if len(got.Paid) != 1 || got.Paid[0].ToolAccountID != 4 {
		t.Fatalf("paid = %+v, want only account 4", got.Paid)
	}
	w := got.Paid[0]
	if w.Utilization == nil || *w.Utilization != 40 || w.Scope != "general" {
		t.Fatalf("window = %+v, want utilization 40 and scope general", w)
	}
	if w.ElapsedPct == nil || *w.ElapsedPct != 60 {
		t.Fatalf("elapsed = %v, want 60 (3 h of 5 h)", w.ElapsedPct)
	}
	if !w.Verdict.Valid() || w.Reserve != nil || w.CacheDurationS != nil {
		t.Fatalf("verdict %q reserve %v cache %v: want a valid verdict and null reserve/cache", w.Verdict, w.Reserve, w.CacheDurationS)
	}

	stale := []QuotaHistorySample{{ToolAccountID: 4, Scope: "general", Window: "5h", Utilization: 40, ResetsAt: &resets, MeasuredAt: now.Add(-6 * time.Hour)}}
	if s := BuildUsageSubscriptions(accounts, stale, nil, now.Add(-24*time.Hour), now).Paid[0]; s.Utilization != nil {
		t.Fatalf("a reading older than the stale delay must not be served as current, got %v", *s.Utilization)
	}
}

func TestBuildUsageHeadlineTakesTheMostPressingVerdict(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	subs := &apiv3.UsageSubscriptionsSummary{Paid: []apiv3.UsagePaidQuotaWindow{
		{ToolAccountID: 1, AccountLabel: "A", Scope: "general", Window: "5h", Verdict: apiv3.QuotaForecastVerdictHolds},
		{ToolAccountID: 2, AccountLabel: "B", Scope: "general", Window: "week", Verdict: apiv3.QuotaForecastVerdictLikelyRunsOut},
		{ToolAccountID: 3, AccountLabel: "C", Scope: "general", Window: "5h", Verdict: apiv3.QuotaForecastVerdictUnknown},
	}}
	h := BuildUsageHeadline(nil, apiv3.UsageMeasureTotals{}, subs, nil, since, until)
	if h.Case != apiv3.UsageHeadlineRunsOut || h.PrimaryAccountID == nil || *h.PrimaryAccountID != 2 || h.AffectedCount != 1 {
		t.Fatalf("headline = %+v, want runs_out on account 2 with 1 affected", h)
	}
	if none := BuildUsageHeadline(nil, apiv3.UsageMeasureTotals{}, nil, nil, since, until); none.Case != apiv3.UsageHeadlineInsufficient || none.PrimaryAccountID != nil {
		t.Fatalf("no paid window = %+v, want insufficient without a primary account", none)
	}
	full := &apiv3.UsageSubscriptionsSummary{Paid: []apiv3.UsagePaidQuotaWindow{{ToolAccountID: 4, Verdict: apiv3.QuotaForecastVerdictFull}}}
	if f := BuildUsageHeadline(nil, apiv3.UsageMeasureTotals{}, full, nil, since, until); f.Case != apiv3.UsageHeadlineExhausted {
		t.Fatalf("full verdict = %q, want exhausted", f.Case)
	}
}

func TestBuildUsageHeadlineCallsAndSharesByTier(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	paid, free := apiv3.BillingTierPaid, apiv3.BillingTierFree
	sess := func(tier *apiv3.BillingTier, calls *int64) apiv3.UsageSessionItem {
		return apiv3.UsageSessionItem{BillingTier: tier, Measures: apiv3.UsageMeasureTotals{Calls: calls}}
	}
	h := BuildUsageHeadline([]apiv3.UsageSessionItem{sess(&paid, i64p(30)), sess(&free, i64p(10))}, apiv3.UsageMeasureTotals{}, nil, nil, since, until)
	if h.PaidCalls == nil || *h.PaidCalls != 30 || h.LocalCalls == nil || *h.LocalCalls != 0 {
		t.Fatalf("calls paid/local = %v/%v, want 30 and a measured 0", h.PaidCalls, h.LocalCalls)
	}
	if h.PaidSharePct == nil || *h.PaidSharePct != 75 || h.FreeSharePct == nil || *h.FreeSharePct != 25 {
		t.Fatalf("shares = %v/%v, want 75/25", h.PaidSharePct, h.FreeSharePct)
	}
	partial := BuildUsageHeadline([]apiv3.UsageSessionItem{sess(&paid, i64p(30)), sess(&free, nil)}, apiv3.UsageMeasureTotals{}, nil, nil, since, until)
	if partial.FreeCalls != nil || partial.FreeCallsPartial || partial.PaidSharePct != nil {
		t.Fatalf("an unreported tier must give null calls and no share, got free=%v partial=%v share=%v", partial.FreeCalls, partial.FreeCallsPartial, partial.PaidSharePct)
	}
	mixedPaid := BuildUsageHeadline([]apiv3.UsageSessionItem{sess(&paid, i64p(30)), sess(&paid, nil), sess(&free, i64p(10))}, apiv3.UsageMeasureTotals{}, nil, nil, since, until)
	if mixedPaid.PaidCalls == nil || *mixedPaid.PaidCalls != 30 || !mixedPaid.PaidCallsPartial {
		t.Fatalf("mixed paid calls = %v (partial=%v), want 30 (partial=true)", mixedPaid.PaidCalls, mixedPaid.PaidCallsPartial)
	}
	if mixedPaid.FreeCalls == nil || *mixedPaid.FreeCalls != 10 || mixedPaid.FreeCallsPartial {
		t.Fatalf("exact free calls = %v (partial=%v), want 10 (partial=false)", mixedPaid.FreeCalls, mixedPaid.FreeCallsPartial)
	}
	if mixedPaid.PaidSharePct != nil || mixedPaid.FreeSharePct != nil || mixedPaid.LocalSharePct != nil {
		t.Fatalf("partial tier must leave shares null, got %v/%v/%v", mixedPaid.PaidSharePct, mixedPaid.FreeSharePct, mixedPaid.LocalSharePct)
	}
	withHandoffs := BuildUsageHeadline(nil, apiv3.UsageMeasureTotals{}, nil, &apiv3.UsageHandoffsSummary{Succeeded: 3, Failed: 1, Sleep: apiv3.UsageSleepSummary{Woken: 2}}, since, until)
	if withHandoffs.HandoffsSucceeded == nil || *withHandoffs.HandoffsSucceeded != 3 ||
		withHandoffs.HandoffsTotal == nil || *withHandoffs.HandoffsTotal != 4 ||
		withHandoffs.WakesCount == nil || *withHandoffs.WakesCount != 2 {
		t.Fatalf("handoffs = %v/%v wakes %v, want 3/4 and 2", withHandoffs.HandoffsSucceeded, withHandoffs.HandoffsTotal, withHandoffs.WakesCount)
	}
	if h.HandoffsSucceeded != nil || h.HandoffsTotal != nil || h.WakesCount != nil {
		t.Fatalf("unknown handoffs must give null counts, got %v/%v/%v", h.HandoffsSucceeded, h.HandoffsTotal, h.WakesCount)
	}
}

func TestBuildUsageLineageOrdersChainOldestFirstWithCauses(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	sess := func(id int64, code string) UsageLineageSession {
		return UsageLineageSession{ID: id, Code: code, Tool: "claude", StartedAt: base.Add(time.Duration(id) * time.Hour)}
	}
	edges := []UsageLineageEdge{
		{PredecessorID: 2, SuccessorID: 3, Trigger: HandoffTriggerManual, RequestedAt: base.Add(5 * time.Hour), DoneAt: base.Add(5*time.Hour + 90*time.Second)},
		{PredecessorID: 1, SuccessorID: 2, Trigger: HandoffTriggerAuto, RequestedAt: base.Add(2 * time.Hour), DoneAt: base.Add(2*time.Hour + 30*time.Second)},
	}
	sessions := []UsageLineageSession{sess(3, "c"), sess(1, "a"), sess(2, "b")}
	for _, from := range []int64{1, 2, 3} {
		steps := BuildUsageLineage(from, edges, sessions, nil)
		if len(steps) != 3 || steps[0].SessionID != 1 || steps[1].SessionID != 2 || steps[2].SessionID != 3 {
			t.Fatalf("from %d: steps = %+v, want 1,2,3 oldest first", from, steps)
		}
	}
	steps := BuildUsageLineage(2, edges, sessions, nil)
	if c := steps[0].HandoffCause; c == nil || *c != apiv3.UsageHandoffCauseContext || *steps[0].HandoffDurationS != 30 {
		t.Fatalf("step 1 cause/duration = %v/%v, want context/30", steps[0].HandoffCause, steps[0].HandoffDurationS)
	}
	if c := steps[1].HandoffCause; c == nil || *c != apiv3.UsageHandoffCauseManual || *steps[1].HandoffDurationS != 90 {
		t.Fatalf("step 2 cause/duration = %v/%v, want manual/90", steps[1].HandoffCause, steps[1].HandoffDurationS)
	}
	if steps[2].HandoffCause != nil || steps[2].HandoffDurationS != nil {
		t.Fatalf("the last step has no outgoing handoff, got %v/%v", steps[2].HandoffCause, steps[2].HandoffDurationS)
	}
}

func TestBuildUsageLineageNilWithoutChainAndSurvivesCycle(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	sessions := []UsageLineageSession{{ID: 1, StartedAt: now}, {ID: 2, StartedAt: now}}
	if got := BuildUsageLineage(1, nil, sessions, nil); got != nil {
		t.Fatalf("a session without handoff has no lineage, got %+v", got)
	}
	cycle := []UsageLineageEdge{
		{PredecessorID: 1, SuccessorID: 2, DoneAt: now, RequestedAt: now},
		{PredecessorID: 2, SuccessorID: 1, DoneAt: now.Add(time.Second), RequestedAt: now},
	}
	if got := BuildUsageLineage(1, cycle, sessions, nil); len(got) != 2 {
		t.Fatalf("a cycle must stop after each session once, got %d steps", len(got))
	}
}

func TestBuildUsageSessionMinutesMeasuresPauseAndEvents(t *testing.T) {
	t.Parallel()

	from := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	to := from.Add(3 * time.Hour)
	mk := func(min int, in, cr, cw int64, cwRep bool, req int64, reqRep bool) UsageMinuteInput {
		return UsageMinuteInput{
			Minute: from.Add(time.Duration(min) * time.Minute), WorkingSeconds: 40,
			Input: in, Output: 5, CacheRead: cr, CacheWrite: cw, CacheWriteReported: cwRep, Requests: req, RequestsReported: reqRep,
		}
	}
	minutes := []UsageMinuteInput{
		mk(0, 100, 900, 0, true, 2, true),
		mk(1, 100, 900, 0, true, 2, true),
		mk(2, 100, 900, 0, true, 2, true),
		mk(60, 120000, 0, 0, true, 3, false), // after a 58 min pause: cold reload
	}
	target := int64(77)
	events := []UsageHandoffEventInput{
		{Kind: apiv3.UsageMinuteEventHandoffOut, At: from.Add(2*time.Minute + 30*time.Second), HandoffID: 9, TargetSessionID: &target},
		{Kind: apiv3.UsageMinuteEventHibernate, At: from.Add(30 * time.Minute), HandoffID: 10},
		{Kind: apiv3.UsageMinuteEventWake, At: to.Add(time.Hour), HandoffID: 10}, // outside the span
	}
	got, totals := BuildUsageSessionMinutes(from, from, to, minutes, events)
	if len(got) != 5 {
		t.Fatalf("listed minutes = %d, want 4 active + 1 event-only (hibernate)", len(got))
	}
	first := got[0]
	if first.Measures.Calls == nil || *first.Measures.Calls != 2 || first.HitRatePct == nil || *first.HitRatePct != 90 || first.PauseSeconds != nil {
		t.Fatalf("first minute = %+v, want 2 calls, 90%% hit rate, no pause", first)
	}
	if got[1].PauseSeconds != nil {
		t.Fatalf("a consecutive minute has no pause, got %v", *got[1].PauseSeconds)
	}
	var cold, handoff, hib bool
	for _, m := range got {
		for _, e := range m.Events {
			switch e.EventKind {
			case apiv3.UsageMinuteEventColdReload:
				cold = m.Minute == from.Add(60*time.Minute).Format(time.RFC3339Nano)
			case apiv3.UsageMinuteEventHandoffOut:
				handoff = e.TargetSessionID != nil && *e.TargetSessionID == 77 && e.HandoffID != nil && *e.HandoffID == 9
			case apiv3.UsageMinuteEventHibernate:
				hib = m.Measures.Input == nil && m.WorkingSeconds == 0
			case apiv3.UsageMinuteEventWake:
				t.Fatalf("an event outside the span must be dropped")
			}
		}
	}
	if !cold || !handoff || !hib {
		t.Fatalf("events cold=%v handoff=%v hibernate=%v, want all three", cold, handoff, hib)
	}
	last := got[len(got)-1]
	if last.PauseSeconds == nil || *last.PauseSeconds != 57*60 {
		t.Fatalf("last minute pause = %v, want 3420 s", last.PauseSeconds)
	}
	if last.Measures.Calls != nil {
		t.Fatalf("calls not reported on the last minute must be null, got %v", *last.Measures.Calls)
	}
	if totals.Input == nil || *totals.Input != 120300 {
		t.Fatalf("totals input = %v, want 120300", totals.Input)
	}
}

func TestUsageQuotaReserveReadsTheRunningOrPreviousCycle(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	resets := now.Add(2 * time.Hour)
	accounts := []UsageAccountInput{{ID: 4, Provider: "anthropic", Label: "Paid", Tier: apiv3.BillingTierPaid}}
	history := []QuotaHistorySample{
		{ToolAccountID: 4, Scope: "general", Window: "5h", Utilization: 40, ResetsAt: &resets, MeasuredAt: now.Add(-time.Minute)},
		{ToolAccountID: 4, Scope: "sonnet", Window: "5h", Utilization: 10, ResetsAt: &resets, MeasuredAt: now.Add(-time.Minute)},
	}
	cycles := PlanUsageQuotaCycles(accounts, history, now)
	if len(cycles) != 1 || cycles[0].Scope != "general" || cycles[0].Previous {
		t.Fatalf("cycles = %+v, want only the running general cycle", cycles)
	}
	if want := resets.Add(-5 * time.Hour); !cycles[0].From.Equal(want) || !cycles[0].To.Equal(now) {
		t.Fatalf("cycle = %v..%v, want %v..%v", cycles[0].From, cycles[0].To, want, now)
	}

	calls := int64(12)
	vol := map[QuotaSeriesKey]UsageCycleVolume{cycles[0].Key(): {Tokens: 5000, Requests: calls, RequestsReported: true, Sessions: 2}}
	got := BuildUsageSubscriptions(accounts, history, vol, now.Add(-24*time.Hour), now)
	var general, scoped *apiv3.UsagePaidQuotaWindow
	for i := range got.Paid {
		if got.Paid[i].Scope == "general" {
			general = &got.Paid[i]
		} else {
			scoped = &got.Paid[i]
		}
	}
	r := general.Reserve
	if r == nil || r.Tokens == nil || *r.Tokens != 5000 || r.Calls == nil || *r.Calls != 12 || r.PreviousCycle ||
		r.ConsumedPct == nil || *r.ConsumedPct != 40 || r.CallsMeasure != apiv3.MeasureMeasured {
		t.Fatalf("reserve = %+v, want 5000 tokens, 12 calls, 40 %% of the running cycle", r)
	}
	if scoped.Reserve != nil {
		t.Fatalf("a model-scoped window must keep a null reserve, got %+v", scoped.Reserve)
	}
	if none := BuildUsageSubscriptions(accounts, history, nil, now.Add(-24*time.Hour), now).Paid[0]; none.Reserve != nil {
		t.Fatalf("an unread volume is null, got %+v", none.Reserve)
	}

	// Right after the reset: the previous cycle, flagged.
	later := resets.Add(time.Minute)
	prev := PlanUsageQuotaCycles(accounts, history, later)
	if len(prev) != 1 || !prev[0].Previous || !prev[0].To.Equal(resets) {
		t.Fatalf("after the reset the cycle = %+v, want the previous one ending at the reset", prev)
	}

	// Sessions that report no request count: tokens known, calls null not_reported; no session: measured 0.
	rr := cycleReserve(cycles[0], UsageCycleVolume{Tokens: 90, Requests: 0, RequestsReported: false, Sessions: 1})
	if rr.Calls != nil || rr.CallsMeasure != apiv3.MeasureNotReported {
		t.Fatalf("unreported calls = %v (%s), want null not_reported", rr.Calls, rr.CallsMeasure)
	}
	if CycleRequestsReported([]CycleMinuteSignal{{HasSessionMetrics: true, MetricsRequestsReported: false, MinuteRequestsReported: true}}) {
		t.Fatalf("session with token metrics and null request count must not report calls even if minute has 0")
	}
	if !CycleRequestsReported([]CycleMinuteSignal{
		{HasSessionMetrics: true, MetricsRequestsReported: false, MinuteRequestsReported: true},
		{HasSessionMetrics: true, MetricsRequestsReported: true, MinuteRequestsReported: true},
	}) {
		t.Fatalf("cycle with at least one reporting session must report calls")
	}
	if !CycleRequestsReported([]CycleMinuteSignal{{HasSessionMetrics: false, MinuteRequestsReported: true}}) {
		t.Fatalf("legacy session without token metrics must fall back to minute requests")
	}
	if rz := cycleReserve(cycles[0], UsageCycleVolume{}); rz.Calls == nil || *rz.Calls != 0 || *rz.Tokens != 0 {
		t.Fatalf("no activity = %+v, want measured zeros", rz)
	}
}

func TestBuildUsageScreenFilterOptionsPreFacetAndNonNil(t *testing.T) {
	t.Parallel()

	win := ParseUsageWindow("1h")
	since := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	until := since.Add(win.Span)

	empty := BuildUsageScreen(win, UsageQueryFilters{
		Window: apiv3.UsageWindow1h, Since: since, Until: until,
		Metric: apiv3.UsageMetricCalls, GroupBy: apiv3.UsageGroupByLevel,
	}, nil, nil)
	if empty.FilterOptions.Accounts == nil || empty.FilterOptions.Projects == nil || empty.FilterOptions.Tools == nil {
		t.Fatalf("empty FilterOptions slices must be non-nil: %+v", empty.FilterOptions)
	}
	if len(empty.FilterOptions.Accounts) != 0 || len(empty.FilterOptions.Projects) != 0 || len(empty.FilterOptions.Tools) != 0 {
		t.Fatalf("expected empty FilterOptions, got %+v", empty.FilterOptions)
	}

	acc1 := int64(10)
	acc2 := int64(20)
	acc3 := int64(30)
	inputs := []UsageScreenSessionInput{
		{
			ID: 1, Tool: "Claude", Repository: "zeta", ToolAccountID: &acc1, AccountLabel: "Work Claude", Provider: "anthropic",
			BillingTier: tierp(apiv3.BillingTierPaid), Level: lvlp(apiv3.CognitiveLevelExpert),
			Samples: []UsageMinuteSample{{Bar: 2, Input: 100}},
		},
		{
			ID: 2, Tool: "gemini", Repository: " alpha ", ToolAccountID: &acc2, AccountLabel: "", Provider: "google",
			BillingTier: tierp(apiv3.BillingTierFree), Level: lvlp(apiv3.CognitiveLevelStandard),
			Samples: []UsageMinuteSample{{Bar: 10, Input: 200}},
		},
		{
			ID: 3, Tool: "codex", Repository: "alpha", ToolAccountID: &acc3, AccountLabel: "", Provider: "",
			BillingTier: tierp(apiv3.BillingTierLocal), Level: lvlp(apiv3.CognitiveLevelBasic),
			Samples: []UsageMinuteSample{{Bar: 10, Input: 300}},
		},
	}

	// Narrow to a single session via facet filters and a slice excluding the others.
	sliceFrom := since.Add(4 * time.Minute)
	sliceTo := since.Add(6 * time.Minute)
	res := BuildUsageScreen(win, UsageQueryFilters{
		Window: apiv3.UsageWindow1h, Since: since, Until: until,
		SliceFrom: &sliceFrom, SliceTo: &sliceTo,
		BillingTier: tierp(apiv3.BillingTierPaid), Tool: strp("claude"), Project: strp("zeta"),
		Metric: apiv3.UsageMetricCalls, GroupBy: apiv3.UsageGroupByLevel,
	}, inputs, nil)

	if len(res.Sessions) != 1 || res.Sessions[0].Item.ID != 1 {
		t.Fatalf("expected only session 1 after filters, got %+v", res.Sessions)
	}
	wantAccounts := []apiv3.UsageFilterAccountOption{
		{ID: 30, Label: "#30"},
		{ID: 20, Label: "google"},
		{ID: 10, Label: "Work Claude"},
	}
	if len(res.FilterOptions.Accounts) != len(wantAccounts) {
		t.Fatalf("FilterOptions.Accounts = %+v, want %+v", res.FilterOptions.Accounts, wantAccounts)
	}
	for i := range wantAccounts {
		if res.FilterOptions.Accounts[i] != wantAccounts[i] {
			t.Fatalf("FilterOptions.Accounts[%d] = %+v, want %+v", i, res.FilterOptions.Accounts[i], wantAccounts[i])
		}
	}
	if len(res.FilterOptions.Projects) != 2 || res.FilterOptions.Projects[0] != "alpha" || res.FilterOptions.Projects[1] != "zeta" {
		t.Fatalf("FilterOptions.Projects = %+v, want [alpha zeta]", res.FilterOptions.Projects)
	}
	if len(res.FilterOptions.Tools) != 3 || res.FilterOptions.Tools[0] != "claude" || res.FilterOptions.Tools[1] != "codex" || res.FilterOptions.Tools[2] != "gemini" {
		t.Fatalf("FilterOptions.Tools = %+v, want [claude codex gemini]", res.FilterOptions.Tools)
	}
}

func TestBuildUsageScreenEstimatedCostUSD(t *testing.T) {
	t.Parallel()

	win := ParseUsageWindow("1h")
	since := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	until := since.Add(win.Span)

	inputs := []UsageScreenSessionInput{
		{
			ID: 1, Tool: "claude-code", Provider: "anthropic", Model: strp("claude-opus-5-5"),
			BillingTier: tierp(apiv3.BillingTierPaid), Open: true, StartedAt: since,
			FullWindowMeasures: NewUsageMeasureTotals(1_000_000, 500_000, 2_000_000, 1_000_000, true, 5, true),
			Samples: []UsageMinuteSample{
				{Bar: 5, Input: 1_000_000, Requests: 1, RequestsReported: true},
				{Bar: 20, Output: 500_000, CacheRead: 2_000_000, CacheWrite: 1_000_000, CacheWriteReported: true, Requests: 4, RequestsReported: true},
			},
		},
		{
			ID: 2, Tool: "gemini", Provider: "google", Model: strp("unknown-free-model"),
			BillingTier: tierp(apiv3.BillingTierFree), StartedAt: since,
			FullWindowMeasures: NewUsageMeasureTotals(500_000, 100_000, 0, 0, false, 2, true),
		},
		{
			ID: 3, Tool: "opencode", Provider: "local", Model: strp("claude-opus-5-5"),
			BillingTier: tierp(apiv3.BillingTierLocal), StartedAt: since,
			FullWindowMeasures: NewUsageMeasureTotals(500_000, 100_000, 0, 0, false, 1, true),
		},
		{
			ID: 4, Tool: "grok", Provider: "xai", Model: strp("grok-build"),
			BillingTier: tierp(apiv3.BillingTierPaid), StartedAt: since,
			FullWindowMeasures: NewUsageMeasureTotals(500_000, 100_000, 0, 0, false, 1, true),
		},
		{
			ID: 5, Tool: "gemini", Provider: "google", Model: strp("gemini-4-neon"),
			BillingTier: tierp(apiv3.BillingTierFree), Open: true, StartedAt: since,
			FullWindowMeasures: NewUsageMeasureTotals(0, 0, 0, 0, false, 0, false),
		},
	}

	full := BuildUsageScreen(win, UsageQueryFilters{
		Window: apiv3.UsageWindow1h, Since: since, Until: until,
		Metric: apiv3.UsageMetricCalls, GroupBy: apiv3.UsageGroupBySession,
	}, inputs, nil)

	byID := make(map[int64]apiv3.UsageSessionItem, len(full.Sessions))
	for _, s := range full.Sessions {
		byID[s.Item.ID] = s.Item
	}
	if got := byID[1].EstimatedCostUSD; got == nil || math.Abs(*got-22.4) > 1e-9 {
		t.Fatalf("paid priced cost = %v, want 22.4", got)
	}
	if got := byID[2].EstimatedCostUSD; got == nil || *got != 0.0 {
		t.Fatalf("free tier cost = %v, want 0.0", got)
	}
	if got := byID[3].EstimatedCostUSD; got != nil {
		t.Fatalf("local tier cost = %v, want nil", *got)
	}
	if got := byID[4].EstimatedCostUSD; got != nil {
		t.Fatalf("unpriced paid cost = %v, want nil", *got)
	}
	if got := byID[5].EstimatedCostUSD; got != nil {
		t.Fatalf("no-usage free cost = %v, want nil", *got)
	}

	// Slice covering only bar 5 (minutes [10..12)) -> only session 1's 1M input ($4.00).
	sliceFrom := since.Add(10 * time.Minute)
	sliceTo := since.Add(12 * time.Minute)
	sliced := BuildUsageScreen(win, UsageQueryFilters{
		Window: apiv3.UsageWindow1h, Since: since, Until: until,
		SliceFrom: &sliceFrom, SliceTo: &sliceTo,
		Metric: apiv3.UsageMetricCalls, GroupBy: apiv3.UsageGroupBySession,
	}, inputs, nil)
	if len(sliced.Sessions) != 1 || sliced.Sessions[0].Item.ID != 1 {
		t.Fatalf("sliced sessions = %+v, want [session 1]", sliced.Sessions)
	}
	if got := sliced.Sessions[0].Item.EstimatedCostUSD; got == nil || math.Abs(*got-4.0) > 1e-9 {
		t.Fatalf("sliced session 1 cost = %v, want 4.0", got)
	}
}

func TestBuildUsageScreenRowByRowCostMinutesAndSlice(t *testing.T) {
	t.Parallel()

	win := ParseUsageWindow("1h")
	since := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	until := since.Add(win.Span)

	pLow := int64(40_000)
	pHigh := int64(150_000)
	cw5m := int64(500_000)
	cw1h := int64(500_000)
	inputs := []UsageScreenSessionInput{
		{
			ID: 10, Tool: "claude-code", Provider: "anthropic", Model: strp("claude-haiku-5-5"),
			BillingTier: tierp(apiv3.BillingTierPaid), Open: true, StartedAt: since,
			FullWindowMeasures: NewUsageMeasureTotals(1_500_000, 0, 0, 1_000_000, true, 5, true),
			Samples: []UsageMinuteSample{
				{Bar: 5, Input: 1_000_000, Requests: 4, RequestsReported: true},
				{Bar: 20, Input: 500_000, CacheWrite: 1_000_000, CacheWriteReported: true, Requests: 1, RequestsReported: true},
			},
			CostMinutes: []UsageCostMinute{
				{Bar: 5, Input: 1_000_000, Requests: 4, RequestsReported: true, PromptTokensPerCall: &pLow},
				{
					Bar: 20, Input: 500_000, CacheWrite: 1_000_000, CacheWriteReported: true,
					CacheWrite5m: &cw5m, CacheWrite1h: &cw1h,
					Requests: 1, RequestsReported: true, PromptTokensPerCall: &pHigh,
				},
			},
		},
	}

	// Bar 5: 1M * $0.10 * 1x = $0.10.
	// Bar 20: (0.5M * $0.10 + 0.5M * $0.10 * 1.25 + 0.5M * $0.10 * 2.0) * 5x = (0.05 + 0.0625 + 0.10) * 5 = $1.0625.
	// Total = $1.1625 (whereas session-level mean would be 1.5M/5 = 300k or if bar5 had 40 calls -> wrong).
	full := BuildUsageScreen(win, UsageQueryFilters{
		Window: apiv3.UsageWindow1h, Since: since, Until: until,
		Metric: apiv3.UsageMetricCalls, GroupBy: apiv3.UsageGroupBySession,
	}, inputs, nil)
	if len(full.Sessions) != 1 || full.Sessions[0].Item.EstimatedCostUSD == nil || math.Abs(*full.Sessions[0].Item.EstimatedCostUSD-1.1625) > 1e-9 {
		t.Fatalf("full row-by-row cost = %+v, want 1.1625", full.Sessions)
	}

	sliceFrom := since.Add(40 * time.Minute)
	sliceTo := since.Add(42 * time.Minute)
	sliced := BuildUsageScreen(win, UsageQueryFilters{
		Window: apiv3.UsageWindow1h, Since: since, Until: until,
		SliceFrom: &sliceFrom, SliceTo: &sliceTo,
		Metric: apiv3.UsageMetricCalls, GroupBy: apiv3.UsageGroupBySession,
	}, inputs, nil)
	if len(sliced.Sessions) != 1 || sliced.Sessions[0].Item.EstimatedCostUSD == nil || math.Abs(*sliced.Sessions[0].Item.EstimatedCostUSD-1.0625) > 1e-9 {
		t.Fatalf("sliced row-by-row cost = %+v, want 1.0625", sliced.Sessions)
	}
}
