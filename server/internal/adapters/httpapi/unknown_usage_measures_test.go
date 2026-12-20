package httpapi

import (
	"testing"
	"time"

	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func TestUsageSumsAndResponsesKeepUnknownApartFromZero(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	modelA := "model-alpha"
	modelB := "model-beta"

	// Session 1: unreported cache_write and unreported requests (provider exposes neither).
	// Session 2: measured cache_write = 0 and measured requests = 3.
	// Session 3: unreported cache_write and measured requests = 2.
	rows := []ports.UsageSessionRow{
		{
			ID: 1, Agent: "a1", AgentType: "tool-a", Machine: "m1", Repo: "repo-a", Adapter: "tool-a",
			Model: &modelA, StartedAt: since, InTok: 1200, OutTok: 300, CRTok: 4000,
			CWTok: 0, CacheWriteReported: false, Requests: 0, RequestsReported: false,
		},
		{
			ID: 2, Agent: "a2", AgentType: "tool-b", Machine: "m1", Repo: "repo-b", Adapter: "tool-b",
			Model: &modelB, StartedAt: since, InTok: 800, OutTok: 200, CRTok: 1000,
			CWTok: 0, CacheWriteReported: true, Requests: 3, RequestsReported: true,
		},
		{
			ID: 3, Agent: "a3", AgentType: "tool-c", Machine: "m1", Repo: "repo-a", Adapter: "tool-c",
			Model: &modelA, StartedAt: since, InTok: 400, OutTok: 100, CRTok: 500,
			CWTok: 0, CacheWriteReported: false, Requests: 2, RequestsReported: true,
		},
	}

	snap := app.UIUsageSnapshot{
		Samples: map[int64][]domain.UsageMinuteSample{
			1: {{Bar: 0, Input: 1200, Output: 300, CacheRead: 4000, CacheWriteReported: false, RequestsReported: false}},
			2: {{Bar: 0, Input: 800, Output: 200, CacheRead: 1000, CacheWrite: 0, CacheWriteReported: true, Requests: 3, RequestsReported: true}},
			3: {{Bar: 0, Input: 400, Output: 100, CacheRead: 500, CacheWriteReported: false, Requests: 2, RequestsReported: true}},
		},
	}

	// Only unreported sessions: totals stay not_reported.
	accOnlyUnrep := usageAccumulation{
		sessionsOut: make([]uiUsageSessionItem, 0),
		engines:     make(map[string]int64),
		repoAgg:     make(map[string]*usageAgg),
		threadAgg:   make(map[int64]*usageAgg),
		launcherAgg: make(map[string]*usageAgg),
		modelInputs: make([]domain.UsageSessionModelInput, 0),
	}
	var toolCache []domain.ToolCacheEfficiencyInput
	accumulateUsageSessions(rows[:1], snap, nil, nil, nil, nil, &accOnlyUnrep, since, now, &toolCache)
	if accOnlyUnrep.cwReported || accOnlyUnrep.reqReported {
		t.Fatalf("expected unreported totals for session 1 alone, got cw=%v req=%v", accOnlyUnrep.cwReported, accOnlyUnrep.reqReported)
	}
	if accOnlyUnrep.sessionsOut[0].CacheWriteMeasure != apiv3.MeasureNotReported {
		t.Fatalf("session 1 CacheWriteMeasure = %q, want not_reported", accOnlyUnrep.sessionsOut[0].CacheWriteMeasure)
	}
	if accOnlyUnrep.sessionsOut[0].RequestsMeasure != domain.RequestsNotReported {
		t.Fatalf("session 1 RequestsMeasure = %q, want not_reported", accOnlyUnrep.sessionsOut[0].RequestsMeasure)
	}
	if sl := accOnlyUnrep.sessionsOut[0].ByReasoning[0]; sl.CacheWriteMeasure != apiv3.MeasureNotReported || sl.RequestsMeasure != apiv3.MeasureNotReported {
		t.Fatalf("session 1 slice measures = (%q, %q), want not_reported", sl.CacheWriteMeasure, sl.RequestsMeasure)
	}

	// Mixed sessions: measured zero on session 2 makes totals/slice measured; repo-b is measured, model-alpha is mixed -> measured.
	accMixed := usageAccumulation{
		sessionsOut: make([]uiUsageSessionItem, 0),
		engines:     make(map[string]int64),
		repoAgg:     make(map[string]*usageAgg),
		threadAgg:   make(map[int64]*usageAgg),
		launcherAgg: make(map[string]*usageAgg),
		modelInputs: make([]domain.UsageSessionModelInput, 0),
	}
	accumulateUsageSessions(rows, snap, nil, nil, nil, nil, &accMixed, since, now, &toolCache)
	if !accMixed.cwReported || accMixed.sumCW != 0 {
		t.Fatalf("mixed cwReported=%v sumCW=%d, want true / 0", accMixed.cwReported, accMixed.sumCW)
	}
	if !accMixed.reqReported || accMixed.sumReq != 5 {
		t.Fatalf("mixed reqReported=%v sumReq=%d, want true / 5", accMixed.reqReported, accMixed.sumReq)
	}
	if accMixed.sessionsOut[1].CacheWriteMeasure != apiv3.MeasureMeasured || accMixed.sessionsOut[1].CacheWrite != 0 {
		t.Fatalf("session 2 should report measured 0 cache_write, got %+v", accMixed.sessionsOut[1])
	}
	groups := buildUsageNamedGroups(accMixed.repoAgg, nil, false, 12)
	if len(groups) != 2 || groups[0].Requests != 2 || groups[0].RequestsMeasure != apiv3.MeasureMeasured {
		t.Fatalf("unexpected repo group 0: %+v", groups)
	}

	// Activity last_hour and capabilities keep nil vs 0 distinct.
	lhUnrep := buildActivityLastHourJSON(1, true, map[int64]ports.ActivityHourSummary{
		1: {WorkingSeconds: 60, InputTokens: 500, OutputTokens: 100, CacheWriteReported: false, RequestsReported: false},
	})
	if lhUnrep.Requests != nil || lhUnrep.RequestsMeasure != apiv3.MeasureNotReported || lhUnrep.CacheWriteMeasure != apiv3.MeasureNotReported {
		t.Fatalf("unexpected unreported last_hour: %+v", lhUnrep)
	}
	zeroReq := 0
	zeroCW := int64(0)
	lhMeasZero := buildActivityLastHourJSON(2, true, map[int64]ports.ActivityHourSummary{
		2: {WorkingSeconds: 60, InputTokens: 500, CacheWriteTokens: 0, CacheWriteReported: true, Requests: 0, RequestsReported: true},
	})
	if lhMeasZero.Requests == nil || *lhMeasZero.Requests != 0 || lhMeasZero.RequestsMeasure != apiv3.MeasureMeasured || lhMeasZero.CacheWriteMeasure != apiv3.MeasureMeasured {
		t.Fatalf("unexpected measured-zero last_hour: %+v", lhMeasZero)
	}

	inTok := int64(100)
	capUnrep := buildSessionUsageSummary(ports.SessionCapabilitiesRow{TokensInput: &inTok, TokensAt: &now})
	if capUnrep.CacheWrite != nil || capUnrep.Requests != nil ||
		capUnrep.CacheWriteMeasure != apiv3.MeasureNotReported || capUnrep.RequestsMeasure != apiv3.MeasureNotReported {
		t.Fatalf("unexpected unreported capabilities usage: %+v", capUnrep)
	}
	capMeasZero := buildSessionUsageSummary(ports.SessionCapabilitiesRow{
		TokensInput: &inTok, TokensCacheWrite: &zeroCW, TokensRequestCount: &zeroReq, TokensAt: &now,
	})
	if capMeasZero.CacheWrite == nil || *capMeasZero.CacheWrite != 0 || capMeasZero.Requests == nil || *capMeasZero.Requests != 0 ||
		capMeasZero.CacheWriteMeasure != apiv3.MeasureMeasured || capMeasZero.RequestsMeasure != apiv3.MeasureMeasured {
		t.Fatalf("unexpected measured-zero capabilities usage: %+v", capMeasZero)
	}

	// Quota account usage summary propagates measure states.
	qEntry := &uiQuotaAccountItem{}
	enrichQuotaAccountEntry(qEntry, 1, "google", nil, ports.OwnerAccountUsageSummary{
		ByAccount: map[int64]ports.AccountUsageSummary{
			1: {
				Last24h: ports.AccountUsageBucket{Tokens: 500, CacheWriteReported: false, RequestsReported: false},
				Last7d:  ports.AccountUsageBucket{Tokens: 500, CacheWriteReported: true, RequestsReported: true},
			},
		},
	}, now)
	if qEntry.Usage24h.CacheWriteMeasure != apiv3.MeasureNotReported || qEntry.Usage24h.RequestsMeasure != apiv3.MeasureNotReported {
		t.Fatalf("expected 24h not_reported, got %+v", qEntry.Usage24h)
	}
	if qEntry.Usage7d.CacheWriteMeasure != apiv3.MeasureMeasured || qEntry.Usage7d.RequestsMeasure != apiv3.MeasureMeasured {
		t.Fatalf("expected 7d measured, got %+v", qEntry.Usage7d)
	}
}
