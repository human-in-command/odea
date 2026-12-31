package ui

import (
	"context"
	"math"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) ComputeUsageSubscriptions(ctx context.Context, userID int64, now time.Time) (apiv3.UsageSubscriptionsResponse, error) {
	accounts, _, err := h.ComputeQuotaAccounts(ctx, userID, now, false)
	if err != nil {
		return apiv3.UsageSubscriptionsResponse{}, err
	}
	items := make([]apiv3.UsageSubscriptionItem, 0, len(accounts))
	for _, acc := range accounts {
		items = append(items, projectUsageSubscriptionItem(acc))
	}
	return apiv3.UsageSubscriptionsResponse{
		Now:           now.UTC().Format(time.RFC3339Nano),
		Subscriptions: items,
	}, nil
}

func projectUsageSubscriptionItem(acc quotaAccountItem) apiv3.UsageSubscriptionItem {
	nextAvailable := acc.Availability.RetryAt
	if nextAvailable == nil {
		nextAvailable = acc.Availability.ResetsAt
	}
	windows := make([]apiv3.UsageSubscriptionWindow, 0, len(acc.Windows))
	for _, w := range acc.Windows {
		shareUsed := domain.QuotaShare(w.Window, w.Utilization)
		var resetsAt *time.Time
		if w.ResetsAt != nil {
			if parsed, err := time.Parse(time.RFC3339Nano, *w.ResetsAt); err == nil {
				resetsAt = &parsed
			}
		}
		windows = append(windows, apiv3.UsageSubscriptionWindow{
			Scope:      w.Scope,
			Window:     w.Window,
			ShareUsed:  shareUsed,
			ShareLeft:  shareLeftFromUsed(shareUsed),
			ResetsAt:   w.ResetsAt,
			StartsAt:   httpx.NullableTimeStr(domain.QuotaWindowStart(w.Window, resetsAt)),
			MeasuredAt: w.MeasuredAt,
			Outdated:   w.Outdated,
		})
	}
	credits := make([]apiv3.UsageSubscriptionCredit, 0)
	for _, a := range acc.Allowances {
		if a.Kind != apiv3.AllowanceKindCredit || a.ExpiresAt == nil {
			continue
		}
		credits = append(credits, apiv3.UsageSubscriptionCredit{
			QuotaKey:   a.QuotaKey,
			ExpiresAt:  *a.ExpiresAt,
			ShareLeft:  shareLeftFromUsed(a.UsedShare),
			MeasuredAt: a.MeasuredAt,
		})
	}
	return apiv3.UsageSubscriptionItem{
		ID:          acc.ID,
		Name:        acc.Label,
		Provider:    acc.Provider,
		BillingTier: acc.BillingTier,
		Availability: apiv3.UsageSubscriptionAvailability{
			Available:       acc.Availability.Available,
			Excluded:        acc.Availability.Excluded,
			Reason:          acc.Availability.Reason,
			NextAvailableAt: nextAvailable,
		},
		Windows: windows,
		Credits: credits,
	}
}

func shareLeftFromUsed(used *float64) *float64 {
	if used == nil {
		return nil
	}
	left := math.Round((100.0-*used)*1e6) / 1e6
	if left < 0 {
		left = 0
	}
	if left > 100 {
		left = 100
	}
	return &left
}
