package domain

import "odea/shared/apiv3"

type ProviderCacheSpec struct {
	SetBy     PromptCacheSetter    `json:"set_by,omitempty"`
	Usual     *apiv3.CacheLifetime `json:"usual,omitempty"`
	Choices   []CacheWriteTTL      `json:"choices,omitempty"`
	PastLimit *apiv3.CacheLifetime `json:"past_limit,omitempty"`
	Source    string               `json:"source,omitempty"`
}
