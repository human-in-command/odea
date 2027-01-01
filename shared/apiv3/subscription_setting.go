package apiv3

import "slices"

type SubscriptionSetting string

const (
	SubscriptionSettingEntrustKey     SubscriptionSetting = "entrust_key"
	SubscriptionSettingMode           SubscriptionSetting = "mode"
	SubscriptionSettingPreferredTool  SubscriptionSetting = "preferred_tool"
	SubscriptionSettingPromptCacheTTL SubscriptionSetting = "prompt_cache_ttl"
	SubscriptionSettingCreditPerMonth SubscriptionSetting = "credit_per_month_usd"
	SubscriptionSettingCreditRenewsOn SubscriptionSetting = "credit_renews_on"
)

func AllSubscriptionSettings() []SubscriptionSetting {
	return []SubscriptionSetting{
		SubscriptionSettingEntrustKey,
		SubscriptionSettingMode,
		SubscriptionSettingPreferredTool,
		SubscriptionSettingPromptCacheTTL,
		SubscriptionSettingCreditPerMonth,
		SubscriptionSettingCreditRenewsOn,
	}
}

func (setting SubscriptionSetting) Valid() bool {
	return slices.Contains(AllSubscriptionSettings(), setting)
}
