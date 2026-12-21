package httpx

import (
	"context"

	"odea/server/internal/domain"
)

type publicNameCacheKey struct{}

type publicNameHint struct{ agentID, sessionID int64 }

// PublicNameCache memoizes public-name resolutions for the lifetime of one
// request, so a handler that resolves names in several places pays for each
// (agent, session hint) once. A request runs on one goroutine.
type PublicNameCache struct {
	byKey map[publicNameHint]domain.PublicAgentName
	// known records the lookups that returned nothing, so they are not repeated.
	known map[publicNameHint]bool
}

// WithPublicNameCache attaches an empty per-request cache to ctx.
func WithPublicNameCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, publicNameCacheKey{}, &PublicNameCache{
		byKey: map[publicNameHint]domain.PublicAgentName{},
		known: map[publicNameHint]bool{},
	})
}

func publicNameCacheFromContext(ctx context.Context) *PublicNameCache {
	c, _ := ctx.Value(publicNameCacheKey{}).(*PublicNameCache)
	return c
}

// ResolveWithCache answers from the cache and asks resolve only for the missing
// agents, keeping the session hint of each agent as the caller gave it.
func (c *PublicNameCache) ResolveWithCache(
	agentIDs []int64,
	sessionByAgent map[int64]int64,
	resolve func(ids []int64, sessions map[int64]int64) map[int64]domain.PublicAgentName,
) map[int64]domain.PublicAgentName {
	out := make(map[int64]domain.PublicAgentName, len(agentIDs))
	var missing []int64
	var missingSessions map[int64]int64
	for _, id := range agentIDs {
		hint := publicNameHint{agentID: id, sessionID: sessionByAgent[id]}
		if !c.known[hint] {
			missing = append(missing, id)
			if sid, ok := sessionByAgent[id]; ok {
				if missingSessions == nil {
					missingSessions = make(map[int64]int64)
				}
				missingSessions[id] = sid
			}
			continue
		}
		if name, ok := c.byKey[hint]; ok {
			out[id] = name
		}
	}
	if len(missing) == 0 {
		return out
	}
	for id, name := range resolve(missing, missingSessions) {
		out[id] = name
	}
	for _, id := range missing {
		hint := publicNameHint{agentID: id, sessionID: sessionByAgent[id]}
		c.known[hint] = true
		if name, ok := out[id]; ok {
			c.byKey[hint] = name
		}
	}
	return out
}

// RequestPublicNames is the cache of the request, nil outside one.
func RequestPublicNames(ctx context.Context) PublicNames {
	if c := publicNameCacheFromContext(ctx); c != nil {
		return c
	}
	return nil
}
