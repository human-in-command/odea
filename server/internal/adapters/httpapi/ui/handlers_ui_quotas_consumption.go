package ui

import (
	"context"
	"slices"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) attachKeyConsumption(ctx context.Context, userID int64, now time.Time, accounts []quotaAccountItem, subscriptions []domain.ToolAccount, known []apiv3.UnreadPart) []apiv3.UnreadPart {
	var keyIDs []int64
	for _, account := range accounts {
		if account.AccessMode == domain.AccessModeAPIKey {
			keyIDs = append(keyIDs, account.ID)
		}
	}
	if len(keyIDs) == 0 || h.deps.GetOwnerKeyUsage == nil {
		return known
	}
	periods, since, until := domain.ConsumptionPeriods(now, h.deps.Location)
	if ids, start := domain.KeyCreditSpend(subscriptions, now, h.deps.Location); len(ids) > 0 && start.Before(since) {
		since = start
	}
	sessions, used, err := h.deps.GetOwnerKeyUsage(ctx, userID, keyIDs, since, until)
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
		accounts[i].Consumption = quotaKeyConsumptionOf(domain.BuildKeyConsumption(sessions, used, accounts[i].ID, periods))
		for _, subscription := range subscriptions {
			if subscription.ID != accounts[i].ID {
				continue
			}
			if window, estimated := domain.KeyCreditWindow(subscription, sessions, now, h.deps.Location); estimated {
				accounts[i].CreditUsedPercent = window.Utilization
			}
		}
	}
	for _, part := range unread.List() {
		if !slices.Contains(known, part) {
			known = append(known, part)
		}
	}
	return known
}

func quotaKeyConsumptionOf(state domain.KeyConsumptionState, totals []domain.ConsumptionTotals) *quotaKeyConsumption {
	periods := make([]quotaConsumptionPeriod, 0, len(totals))
	for _, period := range totals {
		periods = append(periods, quotaConsumptionPeriod{
			Period: period.Period, Tokens: period.Tokens, CostUSD: period.CostUSD, UnpricedModels: period.UnpricedModels,
		})
	}
	return &quotaKeyConsumption{State: state, Periods: periods}
}

func subscriptionsOf(accounts []quotaAccount) []domain.ToolAccount {
	out := make([]domain.ToolAccount, 0, len(accounts))
	for _, account := range accounts {
		out = append(out, account.subscription)
	}
	return out
}
