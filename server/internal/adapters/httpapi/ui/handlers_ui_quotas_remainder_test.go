package ui

import (
	"context"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

func TestComputeQuotaAccountsDerivesRemainderFromWindows(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	expired := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	util := 40.0
	pause := &domain.AccountBackoff{Until: future, N: 1, Reason: "credit"}
	capsPaused := domain.WriteAccountBackoff([]byte(`{"machines":[{"machine":"box","state":"ok","tools":["claude-code"]}]}`), "", pause)
	capsReadablePaused := domain.WriteAccountBackoff([]byte(`{"quotas":{"readable":true},"machines":[{"machine":"box","state":"ok","tools":["claude-code"]}]}`), "", pause)

	repo := &stubUsageSubscriptionsRepo{
		accountsByUser: map[int64][]uiports.UIQuotaAccountRow{
			7: {
				{ID: 1, Provider: "anthropic", Label: "Alice Read", Type: domain.ToolAccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "k1", CapabilitiesRaw: capsPaused},
				{ID: 2, Provider: "anthropic", Label: "Alice Shareless", Type: domain.ToolAccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "k2", CapabilitiesRaw: capsReadablePaused},
				{ID: 3, Provider: "anthropic", Label: "Alice Backoff Only", Type: domain.ToolAccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "k3", CapabilitiesRaw: capsPaused},
			},
		},
		windowsByUser: map[int64][]uiports.UIQuotaWindowRow{
			7: {
				{ToolAccountID: 1, Scope: "session", WindowName: "5h", Utilization: &util, ResetsAt: &expired, MeasuredAt: expired, Source: "probe"},
				{ToolAccountID: 2, Scope: "session", WindowName: "5h", Utilization: nil, ResetsAt: &future, MeasuredAt: now, Source: "probe"},
				{ToolAccountID: 3, Scope: "session", WindowName: "5h", Utilization: &util, ResetsAt: &future, MeasuredAt: now, Source: "backoff"},
			},
		},
	}

	handler := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		UI:    uiapp.NewService(uiapp.Stores{Quotas: repo, DataMarks: repo}, ports.NewFakeClock(now), "test"),
	})
	accounts, _, err := handler.ComputeQuotaAccounts(context.Background(), 7, now, false)
	if err != nil {
		t.Fatalf("ComputeQuotaAccounts: %v", err)
	}
	byID := make(map[int64]quotaAccountItem, len(accounts))
	for _, acc := range accounts {
		byID[acc.ID] = acc
	}
	if byID[1].Availability.Reason == domain.AvailabilityPaused {
		t.Errorf("account 1 availability = %q, want not paused when expired probe window proves shareRead", byID[1].Availability.Reason)
	}
	if byID[2].Availability.Reason != domain.AvailabilityPaused {
		t.Errorf("account 2 availability = %q, want paused when shareless window overrides declared readable capability", byID[2].Availability.Reason)
	}
	if byID[3].Availability.Reason != domain.AvailabilityPaused {
		t.Errorf("account 3 availability = %q, want paused when only backoff window exists", byID[3].Availability.Reason)
	}
}
