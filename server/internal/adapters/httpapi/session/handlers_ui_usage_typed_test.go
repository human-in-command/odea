package session

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// The typed uiUsageResponse must reproduce the exact JSON contract of the
// previous untyped response: same keys, explicit nulls for nullable fields,
// and [] (never null) for the list fields.
func TestUIUsageResponseJSONContract(t *testing.T) {
	empty := uiUsageResponse{
		Totals:          uiUsageTotals{Engines: map[string]int64{}},
		Sessions:        make([]uiUsageSessionItem, 0),
		Repositories:    make([]uiUsageNamedGroup, 0),
		Threads:         make([]uiUsageThreadGroup, 0),
		Models:          make([]uiUsageModelGroup, 0),
		Launchers:       make([]uiUsageNamedGroup, 0),
		QuotaDeltas:     map[string]domain.AccountQuotaDelta{},
		CacheEfficiency: make([]domain.ToolCacheEfficiency, 0),
	}
	emptyRaw, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("marshal empty response: %v", err)
	}
	var emptyTop map[string]json.RawMessage
	if err := json.Unmarshal(emptyRaw, &emptyTop); err != nil {
		t.Fatalf("unmarshal empty response: %v", err)
	}
	wantTop := []string{
		"totals", "sessions", "repositories", "threads", "models", "launchers",
		"quota_deltas", "now", "window", "since", "until", "custom_range",
		"step_s", "bar_count", "measured_since", "cache_efficiency",
	}
	if len(emptyTop) != len(wantTop) {
		t.Fatalf("expected %d top-level keys, got %d (%v)", len(wantTop), len(emptyTop), emptyTop)
	}
	for _, k := range wantTop {
		if _, ok := emptyTop[k]; !ok {
			t.Fatalf("missing top-level key %q in %s", k, emptyRaw)
		}
	}
	for k, want := range map[string]string{
		"sessions": "[]", "repositories": "[]", "threads": "[]",
		"models": "[]", "launchers": "[]", "quota_deltas": "{}",
		"cache_efficiency": "[]",
	} {
		if got := string(emptyTop[k]); got != want {
			t.Fatalf("%q = %s, want %s", k, got, want)
		}
	}
	var tot map[string]json.RawMessage
	_ = json.Unmarshal(emptyTop["totals"], &tot)
	if got := string(tot["engines"]); got != "{}" {
		t.Fatalf("engines = %s, want {}", got)
	}
	if got := string(emptyTop["measured_since"]); got != "null" {
		t.Fatalf("measured_since = %s, want null", got)
	}

	// Filled response: nullable semantics and the exact 42 session keys.
	tier := domain.BillingTierPaid
	share := 12.5
	acc := int64(3)
	tid := int64(11)
	slot := 4
	filled := uiUsageResponse{
		Sessions: []uiUsageSessionItem{{
			ID: 7, Role: usageStrPtr("dev"), Agent: "a", AgentType: "gemini",
			Tool: "gemini", Machine: "m", Repository: "r", Spaces: []string{},
			Level: usageLevelPtr("advanced"), ToolAccountID: &acc,
			BillingTier: &tier, QuotaSharePct: &share, ThreadID: &tid,
			CacheWriteMeasure: apiv3.MeasureNotReported,
			RequestsMeasure:   apiv3.MeasureNotReported,
			Bars:              [][5]int64{{1, 2, 3, 4, 5}},
		}},
		Repositories: []uiUsageNamedGroup{{Name: "repo", Color: &slot}},
		Threads:      []uiUsageThreadGroup{{ID: 11, Subject: "thread 11"}},
		Models:       []uiUsageModelGroup{{Name: "m", Reasoning: usageStrPtr("high")}},
	}
	filledRaw, err := json.Marshal(filled)
	if err != nil {
		t.Fatalf("marshal filled response: %v", err)
	}
	filledBody := string(filledRaw)
	for _, want := range []string{
		`"code":null`, `"role":"dev"`, `"spaces":[]`, `"level":"advanced"`,
		`"tool_account_id":3`, `"billing_tier":"paid"`, `"quota_share_pct":12.5`,
		`"cache_write_measure":"not_reported"`, `"requests_measure":"not_reported"`,
		`"thread_id":11`, `"thread_subject":null`, `"ended_at":null`,
		`"context_used":null`, `"context_max":null`, `"context_nature":null`,
		`"bars":[[1,2,3,4,5]]`, `"color":4`, `"reasoning":"high"`, `"cache_efficiency":null`,
		`"estimated_cost_usd":null`,
	} {
		if !strings.Contains(filledBody, want) {
			t.Fatalf("missing %s in %s", want, filledBody)
		}
	}
	var top map[string]json.RawMessage
	_ = json.Unmarshal(filledRaw, &top)
	var sessList []map[string]json.RawMessage
	if err := json.Unmarshal(top["sessions"], &sessList); err != nil {
		t.Fatalf("unmarshal sessions: %v", err)
	}
	if len(sessList) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessList))
	}
	wantKeys := []string{
		"id", "code", "role", "agent", "agent_type", "tool", "machine", "repository",
		"spaces", "all_spaces", "model", "reasoning", "by_reasoning", "level", "engine",
		"tool_account_id", "provider", "account_label", "billing_tier", "quota_share_pct",
		"messages", "messages_total", "launcher", "thread_id", "thread_subject", "tokens",
		"input", "output", "cache_read", "cache_write", "cache_write_measure", "context_used", "context_max",
		"context_nature", "requests", "requests_measure", "open", "started_at", "ended_at", "bars",
		"cache_efficiency", "estimated_cost_usd",
	}
	sess := sessList[0]
	if len(sess) != len(wantKeys) {
		t.Fatalf("expected %d session keys, got %d (%v)", len(wantKeys), len(sess), sess)
	}
	for _, k := range wantKeys {
		if _, ok := sess[k]; !ok {
			t.Fatalf("missing session key %q in %s", k, filledBody)
		}
	}
}

func TestUIUsageResponseExtendedContract(t *testing.T) {
	t.Parallel()

	calls := int64(12)
	input := int64(400)
	cacheRead := int64(900)
	output := int64(80)
	tier := apiv3.BillingTierPaid
	step := 1800
	lineageCount := 1
	tokens := int64(5600000000)
	consumedPct := 47.0
	zeroPace := 0.0
	resp := uiUsageResponse{
		Filter: &apiv3.UsageFilterState{
			Window:      apiv3.UsageWindow24h,
			BillingTier: &tier,
			Metric:      apiv3.UsageMetricCalls,
			GroupBy:     apiv3.UsageGroupByBillingTier,
		},
		FilterOptions: &apiv3.UsageFilterOptions{
			Accounts: []apiv3.UsageFilterAccountOption{{ID: 1, Label: "main"}},
			Projects: []string{"odea"},
			Tools:    []string{"claude"},
		},
		Headline: &apiv3.UsageHeadline{
			Case: apiv3.UsageHeadlineHolds,
			Measures: apiv3.UsageMeasureTotals{
				Calls:             &calls,
				Input:             &input,
				CacheWrite:        nil,
				CacheWritePartial: false,
				CacheRead:         &cacheRead,
				Output:            &output,
				TotalInput:        nil,
				TotalInputPartial: true,
			},
		},
		Subscriptions: &apiv3.UsageSubscriptionsSummary{
			Paid: []apiv3.UsagePaidQuotaWindow{
				{
					ToolAccountID: 1,
					AccountLabel:  "main",
					Provider:      "provider-a",
					Scope:         "default",
					Window:        "week",
					Verdict:       apiv3.QuotaForecastVerdictHolds,
					RecentPace:    nil,
					UsualPace:     &zeroPace,
					Reserve: &apiv3.UsagePaidQuotaReserve{
						Tokens:        &tokens,
						Calls:         nil,
						CallsMeasure:  apiv3.MeasureNotReported,
						ConsumedPct:   &consumedPct,
						PreviousCycle: false,
					},
				},
				{
					ToolAccountID: 2,
					AccountLabel:  "secondary",
					Provider:      "provider-b",
					Scope:         "default",
					Window:        "week",
					Verdict:       apiv3.QuotaForecastVerdictUnknown,
					RecentPace:    nil,
					UsualPace:     nil,
					Reserve:       nil,
				},
			},
			Free:  []apiv3.UsageAccountActivity{},
			Local: []apiv3.UsageAccountActivity{},
		},
		Rhythm: &apiv3.UsageRhythm{
			StepS:    step,
			BarCount: 1,
			Bars: []apiv3.UsageRhythmBar{{
				Bar: 0,
				Measures: apiv3.UsageMeasureTotals{
					Calls: &calls, Input: &input, CacheRead: &cacheRead, Output: &output,
				},
			}},
		},
		Sessions: []uiUsageSessionItem{{
			ID:           9,
			Spaces:       []string{},
			LineageCount: &lineageCount,
			Lineage: []apiv3.UsageLineageStep{{
				SessionID: 9,
				Tool:      "tool-a",
			}},
		}},
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal extended response: %v", err)
	}
	body := string(raw)
	for _, want := range []string{
		`"filter":{`,
		`"filter_options":{"accounts":[{"id":1,"label":"main"}],"projects":["odea"],"tools":["claude"]}`,
		`"billing_tier":"paid"`,
		`"headline":{`,
		`"case":"holds"`,
		`"cache_write":null`,
		`"total_input":null`,
		`"total_input_partial":true`,
		`"recent_pace":null`,
		`"usual_pace":0`,
		`"reserve":{"tokens":5600000000,"calls":null,"calls_measure":"not_reported","consumed_pct":47,"previous_cycle":false}`,
		`"reserve":null`,
		`"rhythm":{`,
		`"lineage_count":1`,
		`"lineage":[{`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
	for _, omitted := range []string{`"handoffs"`, `"context_cost"`, `"compare"`} {
		if strings.Contains(body, omitted) {
			t.Fatalf("expected unset optional field %s to be omitted in %s", omitted, body)
		}
	}
}

func TestUIUsageSessionItemEstimatedCostAndQuotaShareTool(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	opus := "claude-opus-5-5"
	unknown := "unpriced-model-x"
	accID := int64(10)

	paidRow := sessionports.UsageSessionRow{
		ID: 1, AgentType: "", Adapter: "claude-code", AccountProvider: "anthropic",
		BillingTier: domain.BillingTierPaid, Model: &opus,
		InTok: 1_000_000, OutTok: 500_000, CRTok: 2_000_000, CWTok: 1_000_000, CacheWriteReported: true,
	}
	paidItem := buildUsageSessionItem(paidRow, sessionapp.UIUsageSnapshot{}, nil, nil, opus, "", nil, nil, "claude", nil, nil, nil, nil, 4_500_000, 1_000_000, 0, false)
	if paidItem.EstimatedCostUSD == nil || math.Abs(*paidItem.EstimatedCostUSD-22.4) > 1e-9 {
		t.Fatalf("paid item estimated_cost_usd = %v, want 22.4", paidItem.EstimatedCostUSD)
	}

	freeRow := paidRow
	freeRow.ID = 2
	freeRow.BillingTier = domain.BillingTierFree
	freeRow.Model = &unknown
	freeItem := buildUsageSessionItem(freeRow, sessionapp.UIUsageSnapshot{}, nil, nil, unknown, "", nil, nil, "claude", nil, nil, nil, nil, 4_500_000, 1_000_000, 0, false)
	if freeItem.EstimatedCostUSD == nil || *freeItem.EstimatedCostUSD != 0.0 {
		t.Fatalf("free item estimated_cost_usd = %v, want 0.0", freeItem.EstimatedCostUSD)
	}

	localRow := paidRow
	localRow.ID = 3
	localRow.BillingTier = domain.BillingTierLocal
	localItem := buildUsageSessionItem(localRow, sessionapp.UIUsageSnapshot{}, nil, nil, opus, "", nil, nil, "claude", nil, nil, nil, nil, 4_500_000, 1_000_000, 0, false)
	if localItem.EstimatedCostUSD != nil {
		t.Fatalf("local item estimated_cost_usd = %v, want nil", *localItem.EstimatedCostUSD)
	}

	// Quota share calculation must pass Tool (AgentType -> Adapter fallback) so tool
	// default_cache_write_ttl ("claude-code"=1h 2.0x vs "gemini"=none 1.0x) differentiates weights.
	snap := sessionapp.UIUsageSnapshot{
		QuotaHistory: []domain.QuotaHistorySample{
			{ToolAccountID: accID, Provider: "anthropic", Scope: "opus", Window: "week", Utilization: 10, MeasuredAt: now.Add(-time.Hour)},
			{ToolAccountID: accID, Provider: "anthropic", Scope: "opus", Window: "week", Utilization: 40, MeasuredAt: now},
		},
	}
	rawRows := []sessionports.UsageSessionRow{
		{
			ID: 11, ToolAccountID: &accID, AccountProvider: "anthropic",
			AgentType: "", Adapter: "claude-code", Model: &unknown,
			CWTok: 1_000_000, CacheWriteReported: true,
		},
		{
			ID: 12, ToolAccountID: &accID, AccountProvider: "anthropic",
			AgentType: "gemini", Model: &unknown,
			CWTok: 1_000_000, CacheWriteReported: true,
		},
	}
	shares, _ := computeUsageQuotaShares(rawRows, snap, nil, nil)
	if math.Abs(shares[11]-20.0) > 0.02 || math.Abs(shares[12]-10.0) > 0.02 {
		t.Fatalf("unexpected quota shares with tool TTL fallback: %+v (want 11=20.0, 12=10.0)", shares)
	}

	// Row-by-row CostMinutes with split 5m/1h cache writes and prompt > 100k drives both
	// buildUsageSessionItem and computeUsageQuotaShares.
	haiku := "claude-haiku-5-5"
	pLow := int64(50_000)
	pHigh := int64(150_000)
	cw5m := int64(1_000_000)
	cw1h := int64(0)
	costSnap := sessionapp.UIUsageSnapshot{
		QuotaHistory: snap.QuotaHistory,
		CostMinutes: map[int64][]domain.UsageCostMinute{
			21: {
				{Input: 1_000_000, Requests: 1, RequestsReported: true, PromptTokensPerCall: &pLow},
				{Input: 1_000_000, CacheWrite: 1_000_000, CacheWriteReported: true, CacheWrite5m: &cw5m, CacheWrite1h: &cw1h, Requests: 1, RequestsReported: true, PromptTokensPerCall: &pHigh},
			},
			22: {
				{Input: 1_000_000, Requests: 1, RequestsReported: true, PromptTokensPerCall: &pLow},
			},
		},
	}
	haikuRow := sessionports.UsageSessionRow{
		ID: 21, ToolAccountID: &accID, AgentType: "claude-code", AccountProvider: "anthropic",
		BillingTier: domain.BillingTierPaid, Model: &haiku,
		InTok: 2_000_000, CWTok: 1_000_000, CacheWriteReported: true, Requests: 2, RequestsReported: true,
	}
	haikuItem := buildUsageSessionItem(haikuRow, costSnap, nil, nil, haiku, "", nil, nil, "claude", nil, nil, nil, nil, 3_000_000, 1_000_000, 2, false)
	// Minute 0: $0.10 * 1x = $0.10. Minute 1: ($0.10 + $0.125) * 5x = $1.125. Total = $1.225.
	if haikuItem.EstimatedCostUSD == nil || math.Abs(*haikuItem.EstimatedCostUSD-1.225) > 1e-9 {
		t.Fatalf("row-by-row haiku item cost = %v, want 1.225", haikuItem.EstimatedCostUSD)
	}
	lowRow := sessionports.UsageSessionRow{
		ID: 22, ToolAccountID: &accID, AgentType: "claude-code", AccountProvider: "anthropic",
		BillingTier: domain.BillingTierPaid, Model: &haiku,
		InTok: 1_000_000, Requests: 1, RequestsReported: true,
	}
	minuteShares, _ := computeUsageQuotaShares([]sessionports.UsageSessionRow{haikuRow, lowRow}, costSnap, nil, nil)
	// Weights: 1.225 vs 0.10 (ratio 12.25:1 out of 30% delta).
	want21 := math.Round((30.0*1.225/1.325)*100) / 100
	want22 := math.Round((30.0*0.10/1.325)*100) / 100
	if math.Abs(minuteShares[21]-want21) > 0.02 || math.Abs(minuteShares[22]-want22) > 0.02 {
		t.Fatalf("unexpected row-by-row quota shares: %+v (want 21=%.2f, 22=%.2f)", minuteShares, want21, want22)
	}
}
