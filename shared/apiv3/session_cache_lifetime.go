package apiv3

type SessionCacheLifetime struct {
	Origin    CacheLifetimeOrigin `json:"origin"`
	Lifetime  *CacheLifetime      `json:"lifetime,omitempty"`
	Requested *CacheLifetime      `json:"requested,omitempty"`
}
