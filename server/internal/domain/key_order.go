package domain

import "odea/shared/apiv3"

func BillsAtZero(acc ToolAccount) bool {
	return IsAPIAccount(acc) && acc.AtZero == apiv3.AtZeroBills
}

func LosesUnusedCredit(acc ToolAccount) bool {
	return IsPaidPerUse(acc) && !BillsAtZero(acc) && acc.UnusedCredit == apiv3.UnusedCreditLost
}

func (a *Arbiter) ReadKeyFacts(accounts []ToolAccount) {
	a.PaidPerUse = PaidPerUseOf(accounts)
	a.CreditLost = subscriptionsWhere(accounts, LosesUnusedCredit)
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
