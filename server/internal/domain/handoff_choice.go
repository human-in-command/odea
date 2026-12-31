package domain

import (
	"slices"
	"strings"
	"time"
)

// Odea only when the recorded choice says so; the requester otherwise, since older parameters carry none.
func ChoiceOf(recorded string) string {
	if recorded == ChoiceOdea {
		return ChoiceOdea
	}
	return ChoiceRequester
}

// The same fact as for a launch, so that a first turn failing on the successor
// falls back to the next subscription.
func HandoffLaunchChoice(namesExplicitChoice bool) string {
	if namesExplicitChoice {
		return ChoiceRequester
	}
	return ChoiceOdea
}

// A setup the requester imposed is kept as it is; the launch checks refuse it.
func StoredChoiceNeedsArbitration(choice string, accountID *int64, provider, tool, model string, accounts []ToolAccount, now time.Time) bool {
	if choice != ChoiceOdea {
		return false
	}
	if accountID != nil && *accountID > 0 {
		if acc, ok := indexToolAccounts(accounts)[*accountID]; ok {
			return acc.Suspended || KeyUnusable(acc) || accountQuotaPaused(acc, ScopesForModel(tool, model, acc.Provider), now)
		}
	}
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		return false
	}
	if SuspendedProviders(accounts)[prov] {
		return true
	}
	paused := QuotaPausedProviders(accounts, now)
	return slices.ContainsFunc(holdingQuotas(ScopesForModel(tool, model, prov)), func(q string) bool { return paused[quotaFlagKey(prov, q)] })
}
