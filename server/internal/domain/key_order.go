package domain

import (
	"slices"

	"odea/shared/apiv3"
)

func BillsAtZero(acc ToolAccount) bool {
	return IsAPIAccount(acc) && acc.AtZero == apiv3.AtZeroBills
}

func LosesUnusedCredit(acc ToolAccount) bool {
	return IsPaidPerUse(acc) && !BillsAtZero(acc) && acc.UnusedCredit == apiv3.UnusedCreditLost
}

func paidPerUseAmong(acc ToolAccount, windows []QuotaWindow) bool {
	return IsPaidPerUse(acc) && !slices.ContainsFunc(windows, func(window QuotaWindow) bool {
		return window.ToolAccountID == acc.ID && window.Source == QuotaSourceEstimate
	})
}

func (a *Arbiter) ReadKeyFacts(accounts []ToolAccount, windows []QuotaWindow) {
	a.PaidPerUse = subscriptionsWhere(accounts, func(acc ToolAccount) bool { return paidPerUseAmong(acc, windows) })
	a.BillsAtZero = subscriptionsWhere(accounts, BillsAtZero)
}

func subscriptionsWhere(accounts []ToolAccount, holds func(ToolAccount) bool) map[string]bool {
	out := make(map[string]bool, len(accounts)*2)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		held := holds(acc)
		if acc.ID > 0 {
			out[SubscriptionKey(acc.ID, prov)] = held
		}
		if previous, ok := out[prov]; prov != "" && (!ok || previous) {
			out[prov] = held
		}
	}
	return out
}
