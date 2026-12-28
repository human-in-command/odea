package ui

import (
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func TestUIQuotasJudgesAccountAndItsWindows(t *testing.T) {
	handler := &Handler{deps: Deps{}}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	row := uiports.UIQuotaAccountRow{ID: 13, Provider: "anthropic", Type: domain.ToolAccountTypeSubscription}
	caps := domain.ReadCapabilities(nil)
	acc := quotaAccount{entry: newQuotaAccountEntry(row, caps), caps: caps, provider: row.Provider}
	full, used, limit := 100.0, 50.0, 50.0
	resetsAt := now.Add(time.Hour)
	key, candidate := quotaWindowCandidate(uiports.UIQuotaWindowRow{
		ToolAccountID: 13, Scope: "main", WindowName: "day", Utilization: &full, ResetsAt: &resetsAt,
		MeasuredAt: now.Add(-domain.QuotaStaleAfter - time.Minute), Source: "connector",
		Used: &used, Limit: &limit,
	}, now)

	out := handler.assembleQuotaAccounts(t.Context(), 1, now, []quotaAccount{acc},
		map[int64]map[string]quotaDedupEntry{13: {key: candidate}}, map[int64][]string{13: {key}},
		httpx.OwnerAccountUsageSummary{}, nil, nil)

	got := out[0].Availability
	if got.Reason != domain.AvailabilityFull || got.Available || got.Excluded ||
		got.ResetsAt == nil || *got.ResetsAt != resetsAt.Format(time.RFC3339Nano) {
		t.Fatalf("availability = %+v, want full until the reset", got)
	}
	window := out[0].Quotas[0]
	if window.Level == nil || *window.Level != apiv3.QuotaLevelBlocked || !window.Outdated ||
		window.Used == nil || *window.Used != 50 || window.Limit == nil || *window.Limit != 50 {
		t.Fatalf("window = %+v, want blocked, outdated, 50 of 50", window)
	}
}
