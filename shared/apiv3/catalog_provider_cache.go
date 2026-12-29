package apiv3

type CatalogProviderCache struct {
	SetBy     PromptCacheSetter   `json:"set_by,omitempty"`
	Usual     *CacheLifetime      `json:"usual,omitempty"`
	Choices   []PromptCacheChoice `json:"choices,omitempty"`
	PastLimit *CacheLifetime      `json:"past_limit,omitempty"`
	Source    string              `json:"source,omitempty"`
}
