package session

import (
	"math"
	sessionapp "odea/server/internal/app/session"
	"testing"
	"time"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

func uiSessionListRowWithUsage(id int64) sessionports.UISessionListRow {
	in := int64(1200000)
	out := int64(340000)
	cr := int64(9000000)
	cw := int64(1500000)
	req := 42
	ctxUsed := 50000
	ctxMax := 200000
	return sessionports.UISessionListRow{
		ID: id, AgentID: 1, MachineID: 10, Code: "s1", Agent: "alice",
		StartedAt:       time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		LastSeenAt:      time.Date(2026, 12, 1, 10, 5, 0, 0, time.UTC),
		AccountProvider: "z-ai", AccountLabel: "Z.ai", BillingTier: domain.BillingTierPaid,
		CtxUsed: &ctxUsed, CtxMax: &ctxMax,
		TokensInput: &in, TokensOutput: &out, TokensCacheRead: &cr, TokensCacheWrite: &cw, TokensRequests: &req,
	}
}

func TestBuildUISessionItemExposesUsage(t *testing.T) {
	t.Parallel()
	bCtx := uiSessionBuildContext{now: time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC), snap: sessionapp.UISessionsSnapshot{}}
	item := buildUISessionItem(bCtx, uiSessionListRowWithUsage(11))

	usage := item.Usage
	if usage == nil {
		t.Fatalf("expected a typed usage object, got %#v", item.Usage)
	}
	if got := *usage.Input; got != 1200000 {
		t.Fatalf("unexpected input tokens: %d", got)
	}
	if got := usage.Tokens; got != 1200000+340000+9000000+1500000 {
		t.Fatalf("unexpected total tokens: %d", got)
	}
	if got := *usage.Requests; got != 42 {
		t.Fatalf("unexpected request count: %d", got)
	}
	if item.BillingTier == nil || *item.BillingTier != domain.BillingTierPaid {
		t.Fatalf("unexpected billing tier: %#v", item.BillingTier)
	}
	if item.Metrics == nil {
		t.Fatal("expected the context metrics view to stay present")
	}
}

func TestBuildUISessionItemUsageAbsentWhenUnmeasured(t *testing.T) {
	t.Parallel()
	bCtx := uiSessionBuildContext{now: time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC), snap: sessionapp.UISessionsSnapshot{}}
	item := buildUISessionItem(bCtx, sessionports.UISessionListRow{
		ID: 12, AgentID: 1, MachineID: 10, Code: "s2", Agent: "alice",
		StartedAt:  time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		LastSeenAt: time.Date(2026, 12, 1, 10, 5, 0, 0, time.UTC),
	})
	if item.Usage != nil {
		t.Fatalf("expected no usage object without measured counters, got %#v", item.Usage)
	}
}

func TestBuildUISessionUsageEstimatedCostUSD(t *testing.T) {
	t.Parallel()

	row := uiSessionListRowWithUsage(20)
	glm := "glm-5.3"
	row.Model = &glm
	row.AgentType = "opencode"
	if got := buildUISessionUsage(row).EstimatedCostUSD; got == nil || math.Abs(*got-7.414) > 1e-9 {
		t.Fatalf("paid glm-5.3 cost = %v, want 7.414", got)
	}

	// Empty AgentType falls back to Adapter for Tool catalog resolution.
	opus := "claude-opus-5-5"
	cw := int64(1_000_000)
	adapterRow := sessionports.UISessionListRow{
		ID: 21, Adapter: "claude-code", AccountProvider: "anthropic",
		BillingTier: domain.BillingTierPaid, Model: &opus,
		TokensCacheWrite: &cw,
	}
	if got := buildUISessionUsage(adapterRow).EstimatedCostUSD; got == nil || math.Abs(*got-8.0) > 1e-9 {
		t.Fatalf("adapter fallback claude-opus-5-5 1h cw cost = %v, want 8.0", got)
	}

	freeRow := row
	unknown := "unpriced-model-x"
	freeRow.Model = &unknown
	freeRow.BillingTier = domain.BillingTierFree
	if got := buildUISessionUsage(freeRow).EstimatedCostUSD; got == nil || *got != 0.0 {
		t.Fatalf("free tier cost = %v, want 0.0", got)
	}

	localRow := row
	localRow.BillingTier = domain.BillingTierLocal
	if got := buildUISessionUsage(localRow).EstimatedCostUSD; got != nil {
		t.Fatalf("local tier cost = %v, want nil", *got)
	}

	unpricedRow := row
	unpricedRow.Model = &unknown
	if got := buildUISessionUsage(unpricedRow).EstimatedCostUSD; got != nil {
		t.Fatalf("unpriced paid cost = %v, want nil", *got)
	}

	req := 5
	reqOnlyRow := sessionports.UISessionListRow{
		ID: 22, AgentType: "claude-code", AccountProvider: "anthropic",
		BillingTier: domain.BillingTierFree, Model: &opus,
		TokensRequests: &req,
	}
	reqOnlyUsage := buildUISessionUsage(reqOnlyRow)
	if reqOnlyUsage == nil || reqOnlyUsage.EstimatedCostUSD != nil {
		t.Fatalf("requests-only usage must keep estimated_cost_usd nil, got %+v", reqOnlyUsage)
	}

	// Split 5m (1.25x) vs 1h (2.0x) cache writes from session_metrics differentiate cost.
	cw5m := int64(400_000)
	cw1h := int64(600_000)
	splitRow := sessionports.UISessionListRow{
		ID: 23, AgentType: "claude-code", AccountProvider: "anthropic",
		BillingTier: domain.BillingTierPaid, Model: &opus,
		TokensCacheWrite: &cw, TokensCacheWrite5m: &cw5m, TokensCacheWrite1h: &cw1h,
	}
	// 0.4M * $4 * 1.25 + 0.6M * $4 * 2.0 = 2.0 + 4.8 = 6.8
	if got := buildUISessionUsage(splitRow).EstimatedCostUSD; got == nil || math.Abs(*got-6.8) > 1e-9 {
		t.Fatalf("split 5m/1h claude-opus-5-5 cost = %v, want 6.8", got)
	}
}
