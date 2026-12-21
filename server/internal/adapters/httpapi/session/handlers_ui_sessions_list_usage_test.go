package session

import (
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
