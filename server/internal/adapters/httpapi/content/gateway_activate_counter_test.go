package content

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/ports"
)

// gatewayActivateFailStore is an in-memory RateLimitStore whose reads can be made to fail.
type gatewayActivateFailStore struct {
	readErr error
	sets    int
	states  map[string]ports.RateLimitState
}

func (f *gatewayActivateFailStore) GetRateLimit(_ context.Context, key string) (*ports.RateLimitState, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	st, ok := f.states[key]
	if !ok {
		return nil, nil
	}
	return &st, nil
}

func (f *gatewayActivateFailStore) SetRateLimit(_ context.Context, key string, st ports.RateLimitState, _ time.Duration) error {
	f.sets++
	f.states[key] = st
	return nil
}

func (f *gatewayActivateFailStore) DeleteRateLimit(_ context.Context, key string) error {
	delete(f.states, key)
	return nil
}

func TestGatewayActivateRateLimitCountsInMemoryWhenStoreCannotBeRead(t *testing.T) {
	store := &gatewayActivateFailStore{
		readErr: errors.New("store unavailable"),
		states:  map[string]ports.RateLimitState{},
	}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	h := NewHandler(Deps{Ephemeral: store, Clock: ports.NewFakeClock(now)})
	req := httptest.NewRequest("POST", "/", nil)
	req.RemoteAddr = "198.51.100.9:4000"
	ctx := context.Background()

	for i := 0; i < gatewayActivateRateLimitMax; i++ {
		if err := h.checkGatewayActivateRateLimit(ctx, req); err != nil {
			t.Fatalf("activation %d within the limit was refused: %v", i+1, err)
		}
	}
	if err := h.checkGatewayActivateRateLimit(ctx, req); err == nil {
		t.Fatal("activation over the limit was accepted while the store was unreadable")
	}
	if store.sets != 0 {
		t.Fatalf("stored counter was written while unreadable (%d writes); it must be left untouched", store.sets)
	}
}
