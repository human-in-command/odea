package structures

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func (store *memoryStore) ListReadyWaits(context.Context, int64, int64) ([]domain.ReadyWait, error) {
	return slices.Collect(maps.Values(store.readyWaits)), nil
}

func (store *memoryStore) SaveReadyWait(_ context.Context, _, _ int64, wait domain.ReadyWait) error {
	if store.readyWaits == nil {
		store.readyWaits = map[domain.SeatKey]domain.ReadyWait{}
	}
	store.readyWaits[wait.For] = wait
	return nil
}

func (store *memoryStore) ListSeatPauses(context.Context, int64) (map[int64]domain.OwnerPause, error) {
	return store.ownerWaits, nil
}

type firstRelay struct{ *agreementStore }

func (firstRelay) ChooseLeastLoaded(_ context.Context, lineages []int64) (int64, error) {
	return append(lineages, 0)[0], nil
}

func followedReady(t *testing.T, service *Service, store *memoryStore, after time.Duration) int {
	t.Helper()
	service.clock, store.told = laterClock{after}, map[int64]string{}
	moved, err := service.RunWaitingChanges(t.Context())
	if err != nil {
		t.Fatalf("run the waiting changes: %v", err)
	}
	return moved
}

func TestAnAwaitedReadyIsRemindedThenAskedAbove(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	waiting, _ := service.settler.agreements.(*agreementStore)
	service.settler.relays = firstRelay{waiting}
	validated(t, service, 1, withoutBilling())
	if _, err := service.ReadyForAgent(t.Context(), store.actAs(1, "desk", 51), 1, "", true); err != nil {
		t.Fatalf("the seat above is ready: %v", err)
	}
	if _, err := service.ReadyForAgent(t.Context(), store.actAs(1, "billing", 52), 1, "", true); err != nil {
		t.Fatalf("one of two sessions: %v", err)
	}
	for _, step := range []struct {
		name  string
		after time.Duration
		told  map[int64]string
	}{
		{"before the delay", time.Hour, nil},
		{"only who has not answered is reminded", 2 * time.Hour, map[int64]string{53: "still waits for you"}},
		{"once", 3 * time.Hour, nil},
		{"the seat above", 4 * time.Hour, map[int64]string{51: "odea crew ready 1 --seat billing"}},
		{"its delay starts again", 5 * time.Hour, nil},
		{"the seat above is reminded", 6 * time.Hour, map[int64]string{51: "--seat billing"}},
		{"the owner", 8 * time.Hour, nil},
		{"the end of the way", 40 * time.Hour, nil},
	} {
		followedReady(t, service, store, step.after)
		if len(store.told) != len(step.told) {
			t.Errorf("%s: told %v", step.name, store.told)
		}
		for session, want := range step.told {
			if !strings.Contains(store.told[session], want) {
				t.Errorf("%s: session %d reads %q, want %q", step.name, session, store.told[session], want)
			}
		}
	}
	if kept := store.readyWaits["billing"]; kept.Seat != "" || !slices.Equal(kept.LeftSeats, []domain.SeatKey{"billing", "desk"}) {
		t.Errorf("at last it waits for the owner: %+v", kept)
	}
	if _, err := service.ReadyForAgent(t.Context(), store.actAs(1, "desk", 51), 1, "billing", true); err != nil || store.crews[0].Version != 2 {
		t.Errorf("the seat above may still answer: %v", err)
	}
}

func TestNobodyIsRemindedWhileTheOwnerIsAwaited(t *testing.T) {
	service, store := benchWithAHeldCrew(t)
	validated(t, service, 1, withoutBilling())
	store.ownerWaits = map[int64]domain.OwnerPause{51: {IsWaiting: true}, 52: {IsWaiting: true}, 53: {}}
	followedReady(t, service, store, 3*time.Hour)
	if len(store.told) != 1 || store.told[53] == "" {
		t.Errorf("told %v, want the only session that does not wait for the owner", store.told)
	}
}
