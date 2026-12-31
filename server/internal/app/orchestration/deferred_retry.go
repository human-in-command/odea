package orchestration

// Decisions that a failed read or write kept from being taken, retried by the
// worker: the wake-up of a hibernated handoff, the pause of a free account and
// an out-of-credit report.
// The list lives in memory: a server restart loses it.

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"odea/server/internal/domain"
)

// deferredEntry is one pending retry: a wake-up, a pause or a report, only one.
type deferredEntry struct {
	failedAt time.Time
	wake     *WakeRequest
	pause    *pendingPause
	report   *pendingReport
}

// successLog returns where the successes of the entry's owner are recorded, nil
// when a success does not change what the entry does.
func (e *deferredEntry) successLog() *successLog {
	switch {
	case e.pause != nil:
		return &e.pause.successLog
	case e.report != nil:
		return &e.report.successLog
	}
	return nil
}

type deferredList struct {
	mu      sync.Mutex
	entries map[string]*deferredEntry
}

// put stores entry under key, merged with the one already there. It reports
// false when the list is full.
func (l *deferredList) put(key string, entry deferredEntry) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.entries[key]
	if old == nil && len(l.entries) >= domain.DeferredRetryEntries {
		return false
	}
	// A wake-up asked again is still the same one: its delay runs from the first
	// failure. A newer pause replaces the older one.
	if old != nil && old.wake != nil && entry.wake != nil {
		merged := old.wake.merge(*entry.wake)
		entry.wake, entry.failedAt = &merged, old.failedAt
	}
	if l.entries == nil {
		l.entries = map[string]*deferredEntry{}
	}
	l.entries[key] = &entry
	return true
}

func (l *deferredList) remove(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// removeSame removes key only while it still holds entry: a retry never drops
// what was queued while it ran.
func (l *deferredList) removeSame(key string, entry *deferredEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries[key] == entry {
		delete(l.entries, key)
	}
}

// pending returns the keys and entries held, oldest failure first.
func (l *deferredList) pending() ([]string, map[string]*deferredEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	keys := make([]string, 0, len(l.entries))
	held := make(map[string]*deferredEntry, len(l.entries))
	for k, e := range l.entries {
		keys = append(keys, k)
		held[k] = e
	}
	slices.SortFunc(keys, func(a, b string) int { return held[a].failedAt.Compare(held[b].failedAt) })
	return keys, held
}

// deferRetry queues a retry and says so when the list cannot take it.
func (s *Service) deferRetry(key string, entry deferredEntry) {
	if !s.deferred.put(key, entry) {
		s.deferredLogger().Warn("retry list full, not retried", slog.String("retry", key))
	}
}

func (s *Service) DeferWake(key string, failedAt time.Time, req WakeRequest) {
	s.deferRetry(key, deferredEntry{failedAt: failedAt, wake: &req})
}

func (s *Service) DropDeferredWake(key string) {
	s.deferred.remove(key)
}

func (s *Service) deferredLogger() *slog.Logger {
	if s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

// RetryDeferred runs every pending retry once and reports how many are settled.
// One that still fails is kept until domain.DeferredRetryMax after its first
// failure, then given up with a warning.
func (s *Service) RetryDeferred(ctx context.Context) (int, error) {
	now := s.clock.Now().UTC()
	keys, held := s.deferred.pending()
	settled := 0
	for _, key := range keys {
		entry := held[key]
		var err error
		switch {
		case entry.wake != nil:
			err = s.handoffs.RetryWake(ctx, *entry.wake, entry.failedAt)
		case entry.pause != nil:
			err = s.retryPause(ctx, key, entry)
		case entry.report != nil:
			err = s.retryReport(ctx, key, entry)
		default:
			err = fmt.Errorf("empty retry %s", key)
		}
		if err == nil {
			s.deferred.removeSame(key, entry)
			settled++
			continue
		}
		if domain.DeferredRetryExpired(entry.failedAt, now) {
			s.deferred.removeSame(key, entry)
			s.deferredLogger().Warn("retry given up",
				slog.String("retry", key),
				slog.Duration("after", now.Sub(entry.failedAt)),
				slog.String("error", err.Error()),
			)
		}
	}
	return settled, nil
}
