package domain

import "time"

// Bounds of the retries of a decision that could not be taken because a read or
// a write failed.
const (
	// DeferredRetryMax: how long after the first failure the retries stop.
	DeferredRetryMax = time.Hour
	// DeferredRetryEntries: how many pending retries are kept at once.
	DeferredRetryEntries = 500
	// DeferredRetryMessages: how many messages a pending wake-up keeps.
	DeferredRetryMessages = 20
	// DeferredRetrySuccesses: how many distinct successes a pending pause keeps.
	DeferredRetrySuccesses = 200
)

// DeferredRetryExpired reports whether a retry that failed again is given up.
func DeferredRetryExpired(failedAt, now time.Time) bool {
	return now.Sub(failedAt) >= DeferredRetryMax
}
