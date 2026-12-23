package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/ports"
)

// counterFakeStore is an in-memory RateLimitStore whose reads can be made to fail.
type counterFakeStore struct {
	readErr error
	sets    int
	states  map[string]ports.RateLimitState
}

func (f *counterFakeStore) GetRateLimit(_ context.Context, key string) (*ports.RateLimitState, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	st, ok := f.states[key]
	if !ok {
		return nil, nil
	}
	return &st, nil
}

func (f *counterFakeStore) SetRateLimit(_ context.Context, key string, st ports.RateLimitState, _ time.Duration) error {
	f.sets++
	f.states[key] = st
	return nil
}

func (f *counterFakeStore) DeleteRateLimit(_ context.Context, key string) error {
	delete(f.states, key)
	return nil
}

func TestRecordLoginFailureKeepsCounterWhenStoreCannotBeRead(t *testing.T) {
	const key = "login:test"
	store := &counterFakeStore{
		readErr: errors.New("store unavailable"),
		states:  map[string]ports.RateLimitState{},
	}
	svc := NewService(nil, Stores{}, nil)
	svc.SetEphemeralStore(store)
	keys := []loginRateLimitKey{{key: key, maxFailures: 3, failureWindow: time.Hour}}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

	var delaySec int
	for i := 0; i < 3; i++ {
		delaySec = svc.recordLoginFailure(context.Background(), keys, now)
	}

	if store.sets != 0 {
		t.Fatalf("stored counter was written while unreadable (%d writes); it must be left untouched", store.sets)
	}
	if delaySec <= 0 {
		t.Fatalf("three failures counted in memory returned no delay: %d s", delaySec)
	}
}
