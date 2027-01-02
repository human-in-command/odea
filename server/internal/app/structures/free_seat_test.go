package structures

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const takenRequest = 95

type occupantStore struct {
	occupancies map[int64]domain.SeatOccupancy
	standing    []domain.SeatStandingThread
	ended       map[int64]domain.SeatHoldEnd
	listed      [][]int64
	crewThreads []domain.CrewThreadOrigin
	leaves      []domain.SeatLeave
}

func (store *occupantStore) ListSeatOccupants(_ context.Context, crewIDs []int64) ([]domain.SeatOccupant, error) {
	store.listed = append(store.listed, crewIDs)
	return []domain.SeatOccupant{{CrewID: crewIDs[0], Seat: "desk", SessionID: 51}}, nil
}

func (store *occupantStore) LockSeatOccupancy(_ context.Context, _, sessionID int64) (domain.SeatOccupancy, error) {
	occupancy, found := store.occupancies[sessionID]
	if !found {
		return occupancy, domain.ErrNotFound
	}
	return occupancy, nil
}

func (store *occupantStore) ListSeatStandingThreads(context.Context, int64, int64) ([]domain.SeatStandingThread, error) {
	return store.standing, nil
}

func (store *occupantStore) ListOpenCrewThreads(context.Context, int64) ([]domain.CrewThreadOrigin, error) {
	return store.crewThreads, nil
}

func (store *memoryStore) PassOnRequests(_ context.Context, leave domain.SeatLeave, _ time.Time) ([]domain.MovedRequest, error) {
	if store.ended != nil || slices.ContainsFunc(store.opened, func(opened *openedThread) bool { return opened.left != nil }) {
		return nil, errors.New("the requests pass before the session leaves")
	}
	store.leaves = append(store.leaves, leave)
	store.work.Requests = slices.DeleteFunc(store.work.Requests, func(request domain.SeatWorkRequest) bool {
		return request.MessageID == takenRequest && slices.Contains(leave.Threads, request.ThreadID)
	})
	return nil, nil
}

func (store *occupantStore) EndSeatHold(_ context.Context, _, holdID int64, end domain.SeatHoldEnd, _ time.Time) error {
	store.ended = map[int64]domain.SeatHoldEnd{holdID: end}
	return nil
}

func (store *memoryStore) TellFreedSession(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return store.TellSession(ctx, sessionID, line, now)
}

func seatedDesk(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	service, store := installedCrew(t)
	store.opened = []*openedThread{{}, {}, {}}
	store.occupancies = map[int64]domain.SeatOccupancy{
		51: {HoldID: 7, SessionID: 51, Lineage: 10, Seat: "desk"}, 50: {HoldID: 7, SessionID: 51, Lineage: 10, Seat: "desk"}, 52: {HoldID: 8, SessionID: 52, IsStopping: true},
	}
	store.standing = []domain.SeatStandingThread{{ThreadID: 1, Subject: "Day to day"}, {ThreadID: 2, Subject: "Orders"}, {ThreadID: 3, Subject: "Returns"}}
	store.crewThreads = []domain.CrewThreadOrigin{{ThreadID: 1}, {ThreadID: 2}, {ThreadID: 3}, {ThreadID: 20}}
	return service, store
}

func TestTheFreedSessionLeavesTheThreadsOfItsSeat(t *testing.T) {
	for name, sessionID := range map[string]int64{"itself": 51, "a session it took over from": 50} {
		service, store := seatedDesk(t)
		view, err := service.Free(context.Background(), alice, 1, "desk", sessionID)
		if err != nil || view.Record.ID != 1 || store.ended[7] != domain.SeatHoldFreedByOwner {
			t.Fatalf("%s: %+v, ended %v, %v", name, view.Record, store.ended, err)
		}
		for _, opened := range store.opened {
			if !slices.Equal(opened.left, []int64{51}) {
				t.Errorf("%s: left = %v", name, opened.left)
			}
		}
		const want = `Alice took you out of the seat "Front desk" of the crew "Shop": its brief and its limits no longer apply to you. Go on with your task.` +
			` You left 3 threads (#1 "Day to day", #2 "Orders", #3 "Returns").` + "\n"
		if store.told[51] != want || len(store.told) != 1 {
			t.Errorf("%s: told = %v\nwant %q", name, store.told, want)
		}
	}
}

func TestTheFreedSessionStaysWhereItWasInvitedOrStillHasToAnswer(t *testing.T) {
	service, store := seatedDesk(t)
	store.standing[0].IsInvited = true
	store.work.Requests = []domain.SeatWorkRequest{{MessageID: 90, ThreadID: 2, Subject: "Orders"}, {MessageID: 91, ThreadID: 30, Subject: "Elsewhere"}, {MessageID: 92, ThreadID: 20, Subject: "Invoice 12"}, {MessageID: takenRequest, ThreadID: 3, Subject: "Returns"}}
	if _, err := service.Free(context.Background(), alice, 1, "desk", 51); err != nil {
		t.Fatalf("free: %v", err)
	}
	if store.opened[0].left != nil || store.opened[1].left != nil || !slices.Equal(store.opened[2].left, []int64{51}) {
		t.Errorf("left = %v, %v, %v", store.opened[0].left, store.opened[1].left, store.opened[2].left)
	}
	want := []domain.SeatLeave{{CrewID: 1, Lineages: []int64{10}, Cause: domain.RequestMoveSeatFreed, Threads: []int64{1, 2, 3, 20}}}
	if !reflect.DeepEqual(store.leaves, want) {
		t.Errorf("leaves = %+v, want %+v", store.leaves, want)
	}
	for _, part := range []string{`You left 1 thread (#3 "Returns").`, `still have to answer: 2 open requests (#90 in thread #2 "Orders", #92 in thread #20 "Invoice 12").`} {
		if !strings.Contains(store.told[51], part) {
			t.Errorf("not told %q: %s", part, store.told[51])
		}
	}
}

func TestTheFreedSessionStaysWhereItWasBeforeTheLink(t *testing.T) {
	service, store := seatedDesk(t)
	store.standing[0].WasThereBeforeLink = true
	if _, err := service.Free(context.Background(), alice, 1, "desk", 51); err != nil {
		t.Fatalf("free: %v", err)
	}
	if store.opened[0].left != nil || !slices.Equal(store.opened[1].left, []int64{51}) {
		t.Errorf("left = %v, %v", store.opened[0].left, store.opened[1].left)
	}
	if want := `You left 2 threads (#2 "Orders", #3 "Returns").`; !strings.Contains(store.told[51], want) {
		t.Errorf("not told %q: %s", want, store.told[51])
	}
}

func TestFreeingASeatIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		actor   domain.Actor
		seat    domain.SeatKey
		session int64
		code    apiv3.RefusalCode
	}{
		"an agent":                   {helper, "desk", 51, apiv3.CodeAccessDenied},
		"a guest":                    {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, "desk", 51, apiv3.CodeAccessDenied},
		"another seat":               {alice, "billing", 51, apiv3.CodeNotFound},
		"a session without a seat":   {alice, "desk", 60, apiv3.CodeNotFound},
		"a session already stopping": {alice, "desk", 52, apiv3.CodeAlreadyDone},
	} {
		service, store := seatedDesk(t)
		_, err := service.Free(context.Background(), tc.actor, 1, tc.seat, tc.session)
		wantRefusal(t, name, err, tc.code)
		if store.ended != nil || len(store.told) != 0 || store.opened[0].left != nil {
			t.Errorf("%s: something was written: %v, %v", name, store.ended, store.told)
		}
	}
	service, _ := seatedDesk(t)
	if _, err := service.Free(context.Background(), bob, 1, "desk", 51); err == nil {
		t.Error("another account frees the seat")
	}
}

func TestOnlyTheOwnerReadsWhoHoldsTheSeats(t *testing.T) {
	service, store := installedCrew(t)
	store.listed = nil
	if view, err := service.Read(context.Background(), alice, 1); err != nil || len(view.Occupants) != 1 || len(store.listed) != 1 {
		t.Errorf("owner: %+v, %v", view.Occupants, err)
	}
	if view, err := service.Read(context.Background(), helper, 1); err != nil || view.Occupants != nil || len(store.listed) != 1 {
		t.Errorf("agent: %+v, %v", view.Occupants, err)
	}
}
