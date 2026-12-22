package valkey_test

import (
	"context"
	"testing"

	"odea/server/internal/adapters/valkey"
)

func TestSweepExpiredLeavesExpiryToValkey(t *testing.T) {
	// A nil client proves that the purge sends no command.
	purged, err := valkey.NewEphemeralStore(nil).SweepExpired(context.Background())
	if err != nil || purged != 0 {
		t.Fatalf("SweepExpired() = %d, %v, want 0, nil", purged, err)
	}
}
