package domain

import (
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

func TestComputeUsageBarMediansIgnoresUnreportedBars(t *testing.T) {
	t.Parallel()

	bars := []apiv3.UsageRhythmBar{
		{Bar: 0, Measures: apiv3.UsageMeasureTotals{Calls: i64p(10), Input: i64p(100)}},
		{Bar: 1, Measures: apiv3.UsageMeasureTotals{Calls: nil, Input: nil}},           // empty bar
		{Bar: 2, Measures: apiv3.UsageMeasureTotals{Calls: i64p(0), Input: i64p(200)}}, // measured zero calls
		{Bar: 3, Measures: apiv3.UsageMeasureTotals{Calls: i64p(30), Input: i64p(300)}},
		{Bar: 4, Measures: apiv3.UsageMeasureTotals{Calls: i64p(20), Input: i64p(400)}},
	}
	med := ComputeUsageBarMedians(bars)
	if med.Calls == nil || *med.Calls != 15.0 {
		t.Fatalf("Calls median = %v, want 15.0 (of [0, 10, 20, 30])", med.Calls)
	}
	if med.Input == nil || *med.Input != 250.0 {
		t.Fatalf("Input median = %v, want 250.0 (of [100, 200, 300, 400])", med.Input)
	}
	if med.CacheWrite != nil {
		t.Fatalf("CacheWrite median = %v, want nil when unreported", med.CacheWrite)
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
