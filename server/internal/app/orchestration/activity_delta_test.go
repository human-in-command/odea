package orchestration

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }

func TestComputeTokenDelta(t *testing.T) {
	// First send credits full cumulative snapshot.
	first := computeTokenDelta(nil, domain.SessionTokenBaseline{
		Input:      1000,
		Output:     200,
		CacheRead:  5000,
		CacheWrite: int64Ptr(300),
		Requests:   intPtr(4),
	})
	if first == nil {
		t.Fatal("expected non-nil delta on first send")
	}
	if first.Input != 1000 || first.Output != 200 || first.CacheRead != 5000 || first.CacheWrite == nil || *first.CacheWrite != 300 {
		t.Fatalf("unexpected first delta: %+v", first)
	}
	if first.Requests == nil || *first.Requests != 4 {
		t.Fatalf("expected requests delta 4, got %+v", first.Requests)
	}

	// Incremental send computes exact difference.
	prev := &domain.SessionTokenBaseline{
		Input:      1000,
		Output:     200,
		CacheRead:  5000,
		CacheWrite: int64Ptr(300),
		Requests:   intPtr(4),
	}
	inc := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:      1250,
		Output:     260,
		CacheRead:  5400,
		CacheWrite: int64Ptr(300),
		Requests:   intPtr(6),
	})
	if inc == nil {
		t.Fatal("expected non-nil delta on incremental send")
	}
	if inc.Input != 250 || inc.Output != 60 || inc.CacheRead != 400 || inc.CacheWrite == nil || *inc.CacheWrite != 0 {
		t.Fatalf("unexpected incremental delta: %+v", inc)
	}
	if inc.Requests == nil || *inc.Requests != 2 {
		t.Fatalf("expected requests delta 2, got %+v", inc.Requests)
	}

	// Unreported counters stay nil rather than turning into zero.
	unrep := computeTokenDelta(nil, domain.SessionTokenBaseline{
		Input:     500,
		Output:    100,
		CacheRead: 2000,
	})
	if unrep == nil || unrep.CacheWrite != nil || unrep.Requests != nil {
		t.Fatalf("expected nil CacheWrite and Requests for unreported send, got %+v", unrep)
	}

	// Counter going backwards resets baseline without crediting anything.
	reset := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:      900,
		Output:     200,
		CacheRead:  5000,
		CacheWrite: int64Ptr(300),
		Requests:   intPtr(4),
	})
	if reset != nil {
		t.Fatalf("expected nil delta on counter decrease, got %+v", reset)
	}

	// CacheWrite going backwards resets baseline without crediting anything.
	cwReset := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:      1000,
		Output:     200,
		CacheRead:  5000,
		CacheWrite: int64Ptr(100),
		Requests:   intPtr(4),
	})
	if cwReset != nil {
		t.Fatalf("expected nil delta on cache_write decrease, got %+v", cwReset)
	}

	// Requests going backwards also resets baseline.
	reqReset := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:      1000,
		Output:     200,
		CacheRead:  5000,
		CacheWrite: int64Ptr(300),
		Requests:   intPtr(2),
	})
	if reqReset != nil {
		t.Fatalf("expected nil delta on request decrease, got %+v", reqReset)
	}
}

func TestDistributeWorkingSeconds(t *testing.T) {
	base := time.Date(2026, 12, 2, 15, 0, 40, 0, time.UTC)

	// Non-working previous state credits nothing.
	if got := distributeWorkingSeconds("idle", &base, base.Add(30*time.Second)); len(got) != 0 {
		t.Fatalf("expected empty map for idle state, got %v", got)
	}

	// Working state splits across minute boundary (20s in 15:00, 30s in 15:01).
	now := base.Add(50 * time.Second)
	got := distributeWorkingSeconds("working", &base, now)
	m0 := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	m1 := time.Date(2026, 12, 2, 15, 1, 0, 0, time.UTC)
	if got[m0] != 20 || got[m1] != 30 {
		t.Fatalf("expected {15:00: 20, 15:01: 30}, got %v", got)
	}

	// Elapsed longer than activityWorkMaxDuration (150s) is capped at 150s.
	capped := distributeWorkingSeconds("working", &base, base.Add(10*time.Minute))
	total := 0
	for _, s := range capped {
		total += s
	}
	if total != 150 {
		t.Fatalf("expected capped total 150s, got %d (%v)", total, capped)
	}
}

func TestBuildActivityMinuteRecords(t *testing.T) {
	m0 := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	m1 := time.Date(2026, 12, 2, 15, 1, 0, 0, time.UTC)

	// All zero inputs produce no records.
	if recs := buildActivityMinuteRecords(42, m1, nil, &domain.SessionTokenBaseline{}, "high"); len(recs) != 0 {
		t.Fatalf("expected empty records for zero delta, got %+v", recs)
	}

	recs := buildActivityMinuteRecords(
		42,
		m1,
		map[time.Time]int{m0: 20, m1: 30},
		&domain.SessionTokenBaseline{Input: 100, Output: 25, Requests: intPtr(1)},
		"HIGH",
	)
	if len(recs) != 2 {
		t.Fatalf("expected 2 records, got %d", len(recs))
	}
	if !recs[0].Minute.Equal(m0) || recs[0].WorkingSeconds != 20 || recs[0].InputTokens != 0 || recs[0].CacheWriteTokens != nil || recs[0].Requests != nil || recs[0].Reasoning != "high" {
		t.Fatalf("unexpected first record: %+v", recs[0])
	}
	if !recs[1].Minute.Equal(m1) || recs[1].WorkingSeconds != 30 || recs[1].InputTokens != 100 || recs[1].OutputTokens != 25 || recs[1].CacheWriteTokens != nil || recs[1].Requests == nil || *recs[1].Requests != 1 || recs[1].Reasoning != "high" {
		t.Fatalf("unexpected second record: %+v", recs[1])
	}

	// Measured zero (CacheWrite=0, Requests=0) stays 0 (non-nil), distinct from unreported (nil).
	zero64 := int64(0)
	zero := 0
	measuredZeroRecs := buildActivityMinuteRecords(
		42,
		m1,
		map[time.Time]int{m1: 15},
		&domain.SessionTokenBaseline{Input: 100, CacheWrite: &zero64, Requests: &zero},
		"medium",
	)
	if len(measuredZeroRecs) != 1 ||
		measuredZeroRecs[0].CacheWriteTokens == nil || *measuredZeroRecs[0].CacheWriteTokens != 0 ||
		measuredZeroRecs[0].Requests == nil || *measuredZeroRecs[0].Requests != 0 {
		t.Fatalf("expected non-nil zero CacheWriteTokens and Requests, got %+v", measuredZeroRecs)
	}

	// CacheWrite5m, CacheWrite1h, and PromptTokensPerCall propagate into ActivityMinuteRecord.
	recsSplit := buildActivityMinuteRecords(
		42,
		m1,
		nil,
		&domain.SessionTokenBaseline{
			CacheWrite:          int64Ptr(300),
			CacheWrite5m:        int64Ptr(100),
			CacheWrite1h:        int64Ptr(200),
			PromptTokensPerCall: int64Ptr(125_000),
			Requests:            intPtr(2),
		},
		"high",
	)
	if len(recsSplit) != 1 ||
		recsSplit[0].CacheWrite5mTokens == nil || *recsSplit[0].CacheWrite5mTokens != 100 ||
		recsSplit[0].CacheWrite1hTokens == nil || *recsSplit[0].CacheWrite1hTokens != 200 ||
		recsSplit[0].PromptTokensPerCall == nil || *recsSplit[0].PromptTokensPerCall != 125_000 {
		t.Fatalf("unexpected split/prompt record: %+v", recsSplit)
	}
}

func TestComputeTokenDeltaSplitCacheAndPromptPerCall(t *testing.T) {
	// First send: 2 calls averaging 40k prompt tokens, 5m=100, 1h=200.
	first := computeTokenDelta(nil, domain.SessionTokenBaseline{
		Input:               10_000,
		CacheRead:           70_000,
		CacheWrite:          int64Ptr(300),
		CacheWrite5m:        int64Ptr(100),
		CacheWrite1h:        int64Ptr(200),
		PromptTokensPerCall: int64Ptr(40_000),
		Requests:            intPtr(2),
	})
	if first == nil ||
		first.CacheWrite5m == nil || *first.CacheWrite5m != 100 ||
		first.CacheWrite1h == nil || *first.CacheWrite1h != 200 ||
		first.PromptTokensPerCall == nil || *first.PromptTokensPerCall != 40_000 {
		t.Fatalf("unexpected first split delta: %+v", first)
	}

	// Second send: 2 more calls at 120k each -> cumulative 4 calls averaging 80k.
	// Weighted delta must recover (80k*4 - 40k*2) / 2 = 120k for this minute.
	prev := &domain.SessionTokenBaseline{
		Input:               10_000,
		CacheRead:           70_000,
		CacheWrite:          int64Ptr(300),
		CacheWrite5m:        int64Ptr(100),
		CacheWrite1h:        int64Ptr(200),
		PromptTokensPerCall: int64Ptr(40_000),
		Requests:            intPtr(2),
	}
	inc := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:               20_000,
		CacheRead:           300_000,
		CacheWrite:          int64Ptr(600),
		CacheWrite5m:        int64Ptr(150),
		CacheWrite1h:        int64Ptr(450),
		PromptTokensPerCall: int64Ptr(80_000),
		Requests:            intPtr(4),
	})
	if inc == nil ||
		inc.CacheWrite5m == nil || *inc.CacheWrite5m != 50 ||
		inc.CacheWrite1h == nil || *inc.CacheWrite1h != 250 ||
		inc.PromptTokensPerCall == nil || *inc.PromptTokensPerCall != 120_000 {
		t.Fatalf("unexpected incremental split delta: %+v", inc)
	}

	// No new requests -> PromptTokensPerCall stays nil for the zero-request tick.
	noReq := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:               10_000,
		CacheRead:           70_000,
		CacheWrite:          int64Ptr(300),
		CacheWrite5m:        int64Ptr(100),
		CacheWrite1h:        int64Ptr(200),
		PromptTokensPerCall: int64Ptr(40_000),
		Requests:            intPtr(2),
	})
	if noReq == nil || noReq.PromptTokensPerCall != nil {
		t.Fatalf("expected nil PromptTokensPerCall when delta requests == 0, got %+v", noReq)
	}

	// Decreasing CacheWrite5m or CacheWrite1h resets baseline (returns nil).
	if got := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input: 10_000, CacheRead: 70_000, CacheWrite: int64Ptr(300),
		CacheWrite5m: int64Ptr(50), CacheWrite1h: int64Ptr(200), Requests: intPtr(2),
	}); got != nil {
		t.Fatalf("expected nil delta on CacheWrite5m decrease, got %+v", got)
	}
	if got := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input: 10_000, CacheRead: 70_000, CacheWrite: int64Ptr(300),
		CacheWrite5m: int64Ptr(100), CacheWrite1h: int64Ptr(50), Requests: intPtr(2),
	}); got != nil {
		t.Fatalf("expected nil delta on CacheWrite1h decrease, got %+v", got)
	}
}

func TestComputeTokenDeltaExactPromptTokens(t *testing.T) {
	// Fresh session with exact cumulative PromptTokens: delta == curr.PromptTokens
	// and PromptTokensPerCall derives from exact sum.
	first := computeTokenDelta(nil, domain.SessionTokenBaseline{
		Input:               10_000,
		CacheRead:           70_000,
		PromptTokens:        int64Ptr(80_000),
		PromptTokensPerCall: int64Ptr(40_000),
		Requests:            intPtr(2),
	})
	if first == nil || first.PromptTokens == nil || *first.PromptTokens != 80_000 ||
		first.PromptTokensPerCall == nil || *first.PromptTokensPerCall != 40_000 {
		t.Fatalf("unexpected first exact prompt delta: %+v", first)
	}

	// Incremental send with small delta after many prior requests: exact delta avoids
	// (m2*r2 - m1*r1) rounding error across the 100k threshold.
	prev := &domain.SessionTokenBaseline{
		Input:               100_000,
		CacheRead:           9_900_000,
		PromptTokens:        int64Ptr(10_000_000),
		PromptTokensPerCall: int64Ptr(100_000),
		Requests:            intPtr(100),
	}
	inc := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input:               101_000,
		CacheRead:           10_100_000,
		PromptTokens:        int64Ptr(10_200_001),
		PromptTokensPerCall: int64Ptr(100_000), // rounded mean hides the +1 token above 100k/call!
		Requests:            intPtr(102),
	})
	if inc == nil || inc.PromptTokens == nil || *inc.PromptTokens != 200_001 {
		t.Fatalf("incremental exact PromptTokens = %+v, want 200001", inc)
	}

	// Mid-session connector upgrade (prev has Requests > 0 without PromptTokens):
	// transition minute keeps delta.PromptTokens nil while falling back to mean.
	legacyPrev := &domain.SessionTokenBaseline{
		Input:               10_000,
		CacheRead:           70_000,
		PromptTokensPerCall: int64Ptr(40_000),
		Requests:            intPtr(2),
	}
	transition := computeTokenDelta(legacyPrev, domain.SessionTokenBaseline{
		Input:               20_000,
		CacheRead:           190_000,
		PromptTokens:        int64Ptr(210_000),
		PromptTokensPerCall: int64Ptr(70_000),
		Requests:            intPtr(3),
	})
	if transition == nil || transition.PromptTokens != nil || transition.PromptTokensPerCall == nil || *transition.PromptTokensPerCall != 130_000 {
		t.Fatalf("mid-session transition = %+v, want nil PromptTokens and mean fallback 130000", transition)
	}

	// Decreasing PromptTokens resets baseline without crediting anything.
	if dec := computeTokenDelta(prev, domain.SessionTokenBaseline{
		Input: 100_000, CacheRead: 9_900_000, PromptTokens: int64Ptr(9_999_999), Requests: intPtr(100),
	}); dec != nil {
		t.Fatalf("expected nil delta on PromptTokens decrease, got %+v", dec)
	}

	// buildActivityMinuteRecords propagates exact PromptTokens.
	recs := buildActivityMinuteRecords(42, time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC), nil, inc, "high")
	if len(recs) != 1 || recs[0].PromptTokens == nil || *recs[0].PromptTokens != 200_001 {
		t.Fatalf("buildActivityMinuteRecords PromptTokens = %+v, want 200001", recs)
	}
}
