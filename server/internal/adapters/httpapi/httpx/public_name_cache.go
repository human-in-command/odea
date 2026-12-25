package httpx

import (
	"context"

	"odea/server/internal/reqcache"
)

// PublicNameCache memoizes public-name resolutions for the lifetime of one
// request, shared with PostgreSQL lookups via reqcache.
type PublicNameCache = reqcache.PublicNames

// WithPublicNameCache attaches an empty per-request cache to ctx.
func WithPublicNameCache(ctx context.Context) context.Context {
	return reqcache.WithPublicNames(ctx)
}

func publicNameCacheFromContext(ctx context.Context) *PublicNameCache {
	return reqcache.PublicNamesFrom(ctx)
}

// RequestPublicNames is the cache of the request, nil outside one.
func RequestPublicNames(ctx context.Context) PublicNames {
	if c := publicNameCacheFromContext(ctx); c != nil {
		return c
	}
	return nil
}
