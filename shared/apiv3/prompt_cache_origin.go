package apiv3

type PromptCacheOrigin string

const (
	PromptCacheOriginSession      PromptCacheOrigin = "session"
	PromptCacheOriginSubscription PromptCacheOrigin = "subscription"
)
