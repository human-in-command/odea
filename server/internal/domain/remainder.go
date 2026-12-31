package domain

import "strings"

func RemainderReadable(acc ToolAccount, shareRead, shareless bool) bool {
	if acc.Type != "api" && readProviders[strings.ToLower(strings.TrimSpace(acc.Provider))] {
		return true
	}
	return shareRead || !shareless && declaresQuotaReading(acc.Capabilities)
}

func PausesOnRefusal(acc ToolAccount) bool {
	switch EffectiveAccountBillingTier(acc) {
	case BillingTierFree:
		return true
	case BillingTierPaid:
		return acc.RemainderUnreadable
	default:
		return false
	}
}

func UnreadableRemainders(accounts []ToolAccount) map[string]bool {
	out := make(map[string]bool)
	read := make(map[string]bool)
	for _, acc := range accounts {
		prov := canonicalProvider(acc.Provider)
		if acc.RemainderUnreadable {
			out[SubscriptionKey(acc.ID, acc.Provider)] = true
		} else {
			read[prov] = true
		}
	}
	for _, acc := range accounts {
		if prov := canonicalProvider(acc.Provider); acc.RemainderUnreadable && !read[prov] {
			out[prov] = true
		}
	}
	return out
}

func NoticePauses(acc ToolAccount, detail string) bool {
	if !PausesOnRefusal(acc) {
		return false
	}
	return EffectiveAccountBillingTier(acc) == BillingTierFree || strings.TrimSpace(detail) == "" || IsFailureTriggeringBackoff(detail)
}

func PauseCapabilities(acc ToolAccount) []byte {
	if !PausesOnRefusal(acc) {
		return nil
	}
	return acc.Capabilities
}
