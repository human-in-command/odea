package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type boundedItems struct {
	contentports.ThreadItemRepository
	bound   domain.ThreadItemBound
	items   map[int64]domain.ThreadItem
	failure error
}

func (items boundedItems) FindThreadItemBound(context.Context, int64, int64, int64) (domain.ThreadItemBound, error) {
	return items.bound, items.failure
}

func (items boundedItems) ListThreadItems(context.Context, int64, domain.ThreadItemKind, []int64) (map[int64]domain.ThreadItem, error) {
	return items.items, nil
}

func TestAnItemFromBeforeTheEntryIsNotFoundByItsNumber(t *testing.T) {
	t.Parallel()
	entry := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	store := boundedItems{
		bound: domain.ThreadItemBound{Since: entry, FirstMessageID: 40},
		items: map[int64]domain.ThreadItem{5: {JoinedAt: entry.Add(-time.Hour)}, 6: {JoinedAt: entry.Add(time.Hour)}},
	}
	agent, owner := domain.Actor{Kind: domain.ActorSession, AgentID: 3, SessionID: 4}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	check := func(store boundedItems, actor domain.Actor, item int64) error {
		svc := NewService(nil, Stores{ThreadItems: store}, nil, ports.NewFakeClock(entry), domain.SecretKeyRing{})
		return svc.CheckThreadItem(context.Background(), actor, domain.ThreadItemRef{ThreadID: 10, Kind: domain.ThreadItemFile, ID: item}, true)
	}
	if err := check(store, agent, 5); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("attached before the entry: %v", err)
	}
	if err := check(store, agent, 6); err != nil {
		t.Errorf("attached after the entry: %v", err)
	}
	if err := check(store, agent, 7); err != nil {
		t.Errorf("not in the thread, left to the route: %v", err)
	}
	if err := check(store, owner, 5); err != nil {
		t.Errorf("the owner: %v", err)
	}
	store.failure = errors.New("no answer")
	if err := check(store, agent, 6); err == nil {
		t.Error("a failed reading lets the item through")
	}
}
