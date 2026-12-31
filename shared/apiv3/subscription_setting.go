package apiv3

import "slices"

type SubscriptionSetting string

const (
	SubscriptionSettingEntrustKey     SubscriptionSetting = "entrust_key"
	SubscriptionSettingMode           SubscriptionSetting = "mode"
	SubscriptionSettingPreferredTool  SubscriptionSetting = "preferred_tool"
	SubscriptionSettingPromptCacheTTL SubscriptionSetting = "prompt_cache_ttl"
)

func AllSubscriptionSettings() []SubscriptionSetting {
	return []SubscriptionSetting{
		SubscriptionSettingEntrustKey,
		SubscriptionSettingMode,
		SubscriptionSettingPreferredTool,
		SubscriptionSettingPromptCacheTTL,
	}
}

func (setting SubscriptionSetting) Valid() bool {
	return slices.Contains(AllSubscriptionSettings(), setting)
}
