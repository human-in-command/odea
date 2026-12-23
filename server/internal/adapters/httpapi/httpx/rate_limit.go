package httpx

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// IPRateLimiter enforces per-IP fixed-window rate limits backed by EphemeralStore
// when configured, falling back to a bounded in-memory map otherwise.
type IPRateLimiter struct {
	ephemeral ports.RateLimitStore
	clock     ports.Clock
	mu        sync.Mutex
	memLimits map[string]ports.RateLimitState
}

// NewIPRateLimiter constructs a shared IPRateLimiter.
func NewIPRateLimiter(ephemeral ports.RateLimitStore, clk ports.Clock) *IPRateLimiter {
	if clk == nil {
		clk = ports.RealClock{}
	}
	return &IPRateLimiter{
		ephemeral: ephemeral,
		clock:     clk,
		memLimits: make(map[string]ports.RateLimitState),
	}
}

// Check enforces a per-IP rate limit under prefix and attaches Retry-After on refusal.
func (l *IPRateLimiter) Check(ctx context.Context, prefix string, r *http.Request, maxReq int, window time.Duration, why, whatToDo string) error {
	return l.check(ctx, prefix, r, maxReq, window, why, whatToDo, true)
}

// CheckWithoutRetryAfter enforces a per-IP rate limit under prefix without Retry-After.
func (l *IPRateLimiter) CheckWithoutRetryAfter(ctx context.Context, prefix string, r *http.Request, maxReq int, window time.Duration, why, whatToDo string) error {
	return l.check(ctx, prefix, r, maxReq, window, why, whatToDo, false)
}

func (l *IPRateLimiter) check(ctx context.Context, prefix string, r *http.Request, maxReq int, window time.Duration, why, whatToDo string, withRetryAfter bool) error {
	ip := strings.TrimSpace(ClientIP(r))
	if ip == "" {
		return nil
	}
	key := prefix + ":ip:" + ip
	now := l.clock.Now().UTC()

	l.mu.Lock()
	defer l.mu.Unlock()

	st, found, storeOK := l.loadState(ctx, key)
	if !found || now.Sub(st.UpdatedAt) >= window {
		st = ports.RateLimitState{
			Failures:  1,
			UpdatedAt: now,
			Until:     now.Add(window),
		}
	} else {
		if st.Failures >= maxReq {
			return rateLimitRefusal(st, now, why, whatToDo, withRetryAfter)
		}
		st.Failures++
	}
	l.saveState(ctx, key, st, window, now, storeOK)
	return nil
}

// loadState returns the counter of key. storeOK is false when the ephemeral
// store could not answer: the counter then comes from memory and is not
// written back to the store.
func (l *IPRateLimiter) loadState(ctx context.Context, key string) (st ports.RateLimitState, found, storeOK bool) {
	if l.ephemeral != nil {
		existing, err := l.ephemeral.GetRateLimit(ctx, key)
		if err == nil {
			if existing != nil {
				return *existing, true, true
			}
			return ports.RateLimitState{}, false, true
		}
	}
	existing, ok := l.memLimits[key]
	return existing, ok, false
}

func (l *IPRateLimiter) saveState(ctx context.Context, key string, st ports.RateLimitState, window time.Duration, now time.Time, storeOK bool) {
	if l.ephemeral != nil && storeOK {
		_ = l.ephemeral.SetRateLimit(ctx, key, st, window)
		return
	}
	if len(l.memLimits) > 512 {
		for k, v := range l.memLimits {
			if now.Sub(v.UpdatedAt) >= window {
				delete(l.memLimits, k)
			}
		}
	}
	l.memLimits[key] = st
}

func rateLimitRefusal(st ports.RateLimitState, now time.Time, why, whatToDo string, withRetryAfter bool) error {
	refusal := domain.RateLimited(why, whatToDo)
	if !withRetryAfter {
		return refusal
	}
	retryAfter := int(st.Until.Sub(now).Seconds())
	if retryAfter < 1 {
		retryAfter = 1
	}
	return refusal.WithRetryAfter(retryAfter)
}
