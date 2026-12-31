package providers

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Anthropic's usage API answered 429 after about 36 h of polling every 5 min, and the next reading kept the limit going.
// On 429: Retry-After if given, else 10, 20, 40 min, capped at 1 h; the normal pace returns at the first success.
// The clock is passed in: pure logic, testable without a network.

const Reason429 = "provider: too many requests (429)"

// Reason502 and Reason503: transient gateway / service unavailability causes,
// distinct from 429 quota/rate pauses.
const (
	Reason502 = "provider: bad gateway (502)"
	Reason503 = "provider: service unavailable (503)"
)

const (
	backoffBase = 10 * time.Minute
	backoffCap  = time.Hour

	shortBackoffBase       = 5 * time.Second
	shortBackoffCap        = 60 * time.Second
	shortBackoffRetryLimit = 5 * time.Minute
)

func BackoffDelay(n int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return min(retryAfter, backoffCap)
	}
	d := backoffBase
	for i := 1; i < n && d < backoffCap; i++ {
		d *= 2
	}
	return min(d, backoffCap)
}

func ShortBackoffDelay(n int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return min(retryAfter, shortBackoffRetryLimit)
	}
	d := shortBackoffBase
	for i := 1; i < n && d < shortBackoffCap; i++ {
		d *= 2
	}
	return min(d, shortBackoffCap)
}

func IsTransientHTTPStatus(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable
}

func ReadRetryAfter(value string, now time.Time) time.Duration {
	v := strings.TrimSpace(value)
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil {
		if s > 0 {
			return time.Duration(s) * time.Second
		}
		return 0
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

type Backoff struct {
	mu   sync.Mutex
	n    int
	upTo time.Time
}

func (r *Backoff) Waiting(now time.Time) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.upTo.Sub(now); d > 0 {
		return d
	}
	return 0
}

func (r *Backoff) Failure429(now time.Time, retryAfter time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n++
	r.upTo = now.Add(BackoffDelay(r.n, retryAfter))
}

func (r *Backoff) Success() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n, r.upTo = 0, time.Time{}
}

type TransientBackoff struct {
	mu         sync.Mutex
	n          int
	lastStatus int
	upTo       time.Time
}

func (t *TransientBackoff) Waiting(now time.Time) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	if d := t.upTo.Sub(now); d > 0 {
		return d
	}
	return 0
}

func (t *TransientBackoff) FailureTransient(now time.Time, status int, retryAfter time.Duration) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.n++
	t.lastStatus = status
	d := ShortBackoffDelay(t.n, retryAfter)
	t.upTo = now.Add(d)
	return d
}

func (t *TransientBackoff) Success() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.n, t.lastStatus, t.upTo = 0, 0, time.Time{}
}

func (t *TransientBackoff) ConsecutiveFailures() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.n
}
