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
	out := handler.assembleQuotaAccounts(t.Context(), 1, now, []quotaAccount{acc}, nil, nil, httpx.OwnerAccountUsageSummary{}, nil, nil)
	if len(out) != 1 || len(out[0].Allowances) != 1 {
		t.Fatalf("assembleQuotaAccounts allowances = %+v, want 1", out)
	}
	if out[0].Allowances[0].Payer != domain.AllowancePayerFree {
		t.Fatalf("allowance payer = %q, want %q", out[0].Allowances[0].Payer, domain.AllowancePayerFree)
	}
}

func TestUIQuotasLocalAccountShowsItsSlots(t *testing.T) {
	handler := &Handler{deps: Deps{}}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	row := uiports.UIQuotaAccountRow{ID: 12, Provider: "local", Type: domain.ToolAccountTypeLocal}
	caps := domain.ReadCapabilities(nil)
	acc := quotaAccount{entry: newQuotaAccountEntry(row, caps), caps: caps, provider: row.Provider}
	free, total := 0, 2
	insts := []domain.Installation{{Accounts: []domain.InstallationAccount{{ToolAccountID: 12, AvailableSlots: &free, MaxSlots: &total}}}}

	out := handler.assembleQuotaAccounts(t.Context(), 1, now, []quotaAccount{acc}, nil, nil, httpx.OwnerAccountUsageSummary{}, insts[0].Accounts, nil)

	got := out[0].Allowances
	if len(got) != 1 || got[0].MaxSlots == nil || *got[0].MaxSlots != 2 || got[0].State != domain.AllowanceStateExhausted {
		t.Fatalf("local allowances = %+v, want 0 of 2 slots, exhausted", got)
	}
}
