package ui

import (
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func TestUIQuotasAllowancesReflectBillingTierOverride(t *testing.T) {
	handler := &Handler{deps: Deps{}}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	row := uiports.UIQuotaAccountRow{
		ID:                  11,
		Provider:            "anthropic",
		Label:               "Claude Paid Overridden Free",
		Type:                domain.ToolAccountTypeSubscription,
		BillingTier:         domain.BillingTierPaid,
		BillingTierOverride: domain.BillingTierFree,
	}
	caps := domain.ReadCapabilities(nil)
	acc := quotaAccount{
		entry:               newQuotaAccountEntry(row, caps),
		caps:                caps,
		provider:            row.Provider,
		billingTierOverride: row.BillingTierOverride,
	}
	out := handler.assembleQuotaAccounts(t.Context(), 1, now, []quotaAccount{acc}, nil, nil, httpx.OwnerAccountUsageSummary{})
	if len(out) != 1 || len(out[0].Allowances) != 1 {
		t.Fatalf("assembleQuotaAccounts allowances = %+v, want 1", out)
	}
	if out[0].Allowances[0].Payer != domain.AllowancePayerFree {
		t.Fatalf("allowance payer = %q, want %q", out[0].Allowances[0].Payer, domain.AllowancePayerFree)
	}
}
