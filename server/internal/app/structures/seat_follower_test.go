package structures

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type followedStore struct {
	memoryStore
	followed []domain.FollowedCrew
	requests []domain.AwaitedRequest
	moved    []domain.RequestMoveCause
	wakes    []domain.SeatWake
	woken    []domain.SeatWake
}

func (store *followedStore) ListFollowedCrews(context.Context) ([]domain.FollowedCrew, error) {
	return store.followed, nil
}

func (store *followedStore) ListAwaitedRequests(context.Context, int64) ([]domain.AwaitedRequest, error) {
	return store.requests, nil
}

func (store *followedStore) RemindRequest(context.Context, int64, domain.AwaitedRequest, time.Time) (bool, error) {
	return true, nil
}

func (store *followedStore) MoveRequest(_ context.Context, move domain.RequestMove, _ time.Time) (domain.MovedRequest, bool, error) {
	if move.Request.Request.MessageID == unreadableRequest {
		return domain.MovedRequest{}, false, errors.New("the request cannot be read")
	}
	store.moved = append(store.moved, move.Cause)
	return domain.MovedRequest{Request: move.Request.Request, Receiver: move.Receiver(), IsHanded: true}, true, nil
}

func (store *followedStore) PassOnRequests(context.Context, domain.SeatLeave, time.Time) ([]domain.MovedRequest, error) {
	return nil, nil
}

func (store *followedStore) ForgetRequests(context.Context, int64, []int64) error { return nil }

func (store *followedStore) ClaimSeatWakes(context.Context) ([]domain.SeatWake, error) {
	claimed := store.wakes
	store.wakes = nil
	return claimed, nil
}

func (store *followedStore) WakeHibernatedLineOfSession(_ context.Context, threadID, sessionID int64) (int, error) {
	store.woken = append(store.woken, domain.SeatWake{ThreadID: threadID, SessionID: sessionID})
	if sessionID == 50 {
		return 0, errors.New("the machine refused")
	}
	return 1, nil
}

func TestAFailedRequestDoesNotStopTheOthersOfARemovedCrew(t *testing.T) {
	left := func(message int64) domain.AwaitedRequest {
		return domain.AwaitedRequest{
			IsHolderGone: true, Wait: domain.SeatWait{Seat: "desk"}, Request: domain.RequestFollowupRequest{MessageID: message, ThreadID: 3},
			Requester: domain.GestureActor{Asked: domain.RecordedActor{Agent: 4}, Account: 1},
		}
	}
	held := left(11)
	held.IsHolderGone = false
	store := &followedStore{
		followed: []domain.FollowedCrew{{ID: 7, Owner: 1, IsRemoved: true}},
		requests: []domain.AwaitedRequest{left(unreadableRequest), held, left(12)},
	}
	followed, err := NewSeatFollower(store, nil, nil, store, fixedClock{}).FollowSeatWaits(t.Context())
	if followed != 1 || err == nil || !slices.Equal(store.moved, []domain.RequestMoveCause{domain.RequestMoveCrewRemoved}) {
		t.Errorf("followed = %d, %v, moved %v", followed, err, store.moved)
	}
	if want := []string{"user_1 message_created", "user_1 request_created"}; !slices.Equal(store.signals, want) {
		t.Errorf("signals = %v, want %v", store.signals, want)
	}
}

func TestEverySleepingHolderIsWokenOnce(t *testing.T) {
	due := []domain.SeatWake{{ThreadID: 3, SessionID: 50}, {ThreadID: 3, SessionID: 60}}
	store := &followedStore{wakes: due}
	follower := NewSeatFollower(store, nil, nil, store, fixedClock{})
	follower.SetSleeperWaker(store, store)
	if _, err := follower.FollowSeatWaits(t.Context()); err == nil {
		t.Error("a refused wake is not reported")
	}
	if _, err := follower.FollowSeatWaits(t.Context()); err != nil || !slices.Equal(store.woken, due) {
		t.Errorf("woken = %+v, %v, want %+v", store.woken, err, due)
	}
}

func TestOwnerRequestHandedOnSessionEndRefreshesTheirScreen(t *testing.T) {
	store := &followedStore{wakes: []domain.SeatWake{{ThreadID: 3, OwnerUserID: 1, MessageID: 44}}}
	follower := NewSeatFollower(store, nil, nil, store, fixedClock{})
	follower.SetSleeperWaker(store, nil)
	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("first tick: %v", err)
	}
	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	want := []string{"user_1 message_created", "user_1 request_created"}
	if !slices.Equal(store.signals, want) || len(store.woken) != 0 {
		t.Errorf("signals = %v, woken = %+v, want %v", store.signals, store.woken, want)
	}
}
