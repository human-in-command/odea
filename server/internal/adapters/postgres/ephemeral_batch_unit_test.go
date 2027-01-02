package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestPostgresUpsertPresencesBatchGuardsWithoutPG(t *testing.T) {
	t.Parallel()
	store := NewEphemeralStore(nil, ports.NewFakeClock(time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)))

	if err := store.UpsertPresencesBatch(context.Background(), nil, time.Minute); err != nil {
		t.Fatalf("empty batch: %v", err)
	}
	if err := store.UpsertPresencesBatch(context.Background(), []ports.SessionPresence{{SessionID: 1}}, 0); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("zero ttl err = %v, want ErrInvalidInput", err)
	}
	if hasDuplicatePresenceIDs([]ports.SessionPresence{{SessionID: 3}, {SessionID: 1}, {SessionID: 2}}) {
		t.Fatal("distinct IDs reported as duplicates")
	}
	if !hasDuplicatePresenceIDs([]ports.SessionPresence{{SessionID: 3}, {SessionID: 1}, {SessionID: 3}}) {
		t.Fatal("duplicate IDs not detected")
	}
}
