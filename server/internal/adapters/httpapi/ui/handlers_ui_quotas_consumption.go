package ui

import (
	"context"
	"slices"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) attachKeyConsumption(ctx context.Context, userID int64, now time.Time, accounts []quotaAccountItem, known []apiv3.UnreadPart) []apiv3.UnreadPart {
	var keyIDs []int64
	for _, account := range accounts {
		if account.AccessMode == domain.AccessModeAPIKey {
			keyIDs = append(keyIDs, account.ID)
		}
	}
	if len(keyIDs) == 0 || h.deps.GetOwnerKeyUsage == nil {
		return known
	}
	ranges, until := domain.ConsumptionRanges(now, h.deps.Location)
	since := ranges[0].Since
	for _, span := range ranges {
		if span.Since.Before(since) {
			since = span.Since
		}
	}
	usage, err := h.deps.GetOwnerKeyUsage(ctx, userID, keyIDs, since, until)
	unread := uiapp.NewUnreadParts(h.deps.Logger)
	unread.Read(ctx, apiv3.UnreadPartAccountUsage, err)
	for i := range accounts {
		if accounts[i].AccessMode != domain.AccessModeAPIKey {
			continue
		}
		if err != nil {
			accounts[i].Consumption = &quotaKeyConsumption{State: domain.KeyConsumptionUnreadable, Periods: []quotaConsumptionPeriod{}}
			continue
		}
		accounts[i].Consumption = quotaKeyConsumptionOf(domain.BuildKeyConsumption(usage, accounts[i].ID, ranges))
	}
	for _, part := range unread.List() {
		if !slices.Contains(known, part) {
			known = append(known, part)
		}
	}
	return known
}

func quotaKeyConsumptionOf(consumption domain.KeyConsumption) *quotaKeyConsumption {
	periods := make([]quotaConsumptionPeriod, 0, len(consumption.Periods))
	for _, totals := range consumption.Periods {
		periods = append(periods, quotaConsumptionPeriod{
			Period: totals.Period, Tokens: totals.Tokens, CostUSD: totals.CostUSD, UnpricedModels: totals.UnpricedModels,
		})
	}
	return &quotaKeyConsumption{State: consumption.State, Periods: periods}
}
