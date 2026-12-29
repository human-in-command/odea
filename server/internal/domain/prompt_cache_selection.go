package domain

import "odea/shared/apiv3"

type PromptCacheSelection struct {
	TTL    CacheWriteTTL
	Origin apiv3.PromptCacheOrigin
}
