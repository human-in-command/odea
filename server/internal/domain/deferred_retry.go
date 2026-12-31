package domain

import "time"

const (
	DeferredRetryMax       = time.Hour
	DeferredRetryEntries   = 500
	DeferredRetryMessages  = 20
	DeferredRetrySuccesses = 200
)

func DeferredRetryExpired(failedAt, now time.Time) bool {
	return now.Sub(failedAt) >= DeferredRetryMax
}
