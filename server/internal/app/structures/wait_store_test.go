package structures

import (
	"context"
	"slices"
	"strings"
	"time"

	"odea/server/internal/domain"
)

const unreadableRequest = 901

type waitKey struct{ change, crew int64 }

type waitStore struct {
	seatPlaces  map[int64][]domain.SeatPlaceLoad
	asked       map[waitKey][]domain.SeatReadiness
	work        domain.SeatWork
	passed      map[int64][]int64
	readers     map[int64][]int64
	stopping    []domain.StoppingSession
	stopped     []int64
	launched    map[int64]bool
	readyWaits  map[domain.SeatKey]domain.ReadyWait
	ownerWaits  map[int64]domain.OwnerPause
	removalFact domain.CrewRemovalFacts
}

func (store *memoryStore) seat(crewID int64, seat domain.SeatKey, sessions ...int64) {
	if store.seated == nil {
		store.seated = map[domain.SeatKey][]int64{}
	}
	if store.seatPlaces == nil {
		store.seatPlaces = map[int64][]domain.SeatPlaceLoad{}
	}
	for _, session := range sessions {
		store.seatPlaces[crewID] = append(store.seatPlaces[crewID], domain.SeatPlaceLoad{
			SeatPlace: domain.SeatPlace{HoldID: session, Seat: seat, SessionID: session, Lineage: session, IsAwake: true},
		})
		store.seated[seat] = append(store.seated[seat], session)
		store.crews[crewID-1].Held[seat]++
	}
}

func (store *memoryStore) actAs(crewID int64, seat domain.SeatKey, session int64) domain.Actor {
	store.caller = domain.StructureCaller{Sessions: []int64{session}, CrewID: crewID, Seat: seat}
	return domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: session}
}

func (store *memoryStore) ListWaitingChanges(context.Context) ([]domain.WaitingCrewChange, error) {
	var found []domain.WaitingCrewChange
	for _, change := range store.changes {
		for _, touched := range change.Crews {
			if touched.State == domain.CrewChangeWaiting {
				decidedBy := change.AuthorSessionID
				if change.Answer != nil {
					decidedBy = nil
				}
				found = append(found, domain.WaitingCrewChange{
					ChangeID: change.ID, CrewID: touched.CrewID, OwnerUserID: 1, StructureID: change.StructureID, Version: change.Version,
					Gesture: change.Gesture, DecidedBy: decidedBy, Since: change.CreatedAt, Asked: slices.Clone(store.asked[waitKey{change.ID, touched.CrewID}]),
				})
			}
		}
	}
	return found, nil
}

func (store *memoryStore) GetWaitingChange(ctx context.Context, crewID int64) (*domain.WaitingCrewChange, error) {
	found, err := store.ListWaitingChanges(ctx)
	for _, waiting := range found {
		if waiting.CrewID == crewID {
			return &waiting, err
		}
	}
	return nil, err
}

func (store *memoryStore) SettleCrewChange(_ context.Context, changeID, crewID int64, state domain.CrewChangeState, now time.Time) error {
	for index, touched := range store.changes[changeID-1].Crews {
		if touched.CrewID == crewID && touched.State == domain.CrewChangeWaiting {
			store.changes[changeID-1].Crews[index].State, store.changes[changeID-1].Crews[index].SettledAt = state, &now
			return nil
		}
	}
	return domain.ErrConflict
}

func (store *memoryStore) CancelWaitingRemoval(_ context.Context, changeID, crewID int64, now time.Time) error {
	delete(store.asked, waitKey{changeID, crewID})
	return store.SettleCrewChange(context.Background(), changeID, crewID, domain.CrewChangeReplaced, now)
}

func (store *memoryStore) SaveReadiness(_ context.Context, changeID, crewID int64, asked []domain.SeatReadiness) error {
	if store.asked == nil {
		store.asked = map[waitKey][]domain.SeatReadiness{}
	}
	key := waitKey{changeID, crewID}
	for _, seat := range asked {
		store.asked[key] = append(slices.DeleteFunc(store.asked[key], func(known domain.SeatReadiness) bool { return known.HoldID == seat.HoldID }), seat)
	}
	return nil
}

func (store *memoryStore) ListSeatPlaces(_ context.Context, crewID int64) ([]domain.SeatPlace, error) {
	var places []domain.SeatPlace
	for _, load := range store.seatPlaces[crewID] {
		places = append(places, load.SeatPlace)
	}
	return places, nil
}

func (store *memoryStore) ListSeatPlaceLoads(_ context.Context, crewID int64) ([]domain.SeatPlaceLoad, error) {
	return slices.Clone(store.seatPlaces[crewID]), nil
}

func (store *memoryStore) StopSeat(_ context.Context, crewID int64, seat, _ domain.SeatKey, _ time.Time) error {
	for _, load := range store.seatPlaces[crewID] {
		if load.Seat == seat {
			store.stopping = append(store.stopping, domain.StoppingSession{SessionID: load.SessionID, CrewID: crewID, OwnerUserID: 1})
		}
	}
	store.seatPlaces[crewID] = slices.DeleteFunc(slices.Clone(store.seatPlaces[crewID]), func(load domain.SeatPlaceLoad) bool { return load.Seat == seat })
	delete(store.seated, seat)
	return nil
}

func (store *memoryStore) StopCrewLaunchedHolds(_ context.Context, crewID int64, _ time.Time) (map[domain.SeatKey][]int64, error) {
	stopped := map[domain.SeatKey][]int64{}
	var kept []domain.SeatPlaceLoad
	for _, load := range store.seatPlaces[crewID] {
		if store.launched[load.SessionID] {
			store.stopping = append(store.stopping, domain.StoppingSession{SessionID: load.SessionID, CrewID: crewID, OwnerUserID: 1})
			stopped[load.Seat] = append(stopped[load.Seat], load.SessionID)
			store.seated[load.Seat] = slices.DeleteFunc(slices.Clone(store.seated[load.Seat]), func(id int64) bool { return id == load.SessionID })
			continue
		}
		kept = append(kept, load)
	}
	if store.seatPlaces != nil {
		store.seatPlaces[crewID] = kept
	}
	return stopped, nil
}

func (store *memoryStore) ReadCrewRemovalFacts(_ context.Context, _, _, _ int64, _ time.Time) (domain.CrewRemovalFacts, error) {
	return store.removalFact, nil
}

func (store *memoryStore) ListStoppingSessions(context.Context, time.Time) ([]domain.StoppingSession, error) {
	return store.stopping, nil
}

func (store *memoryStore) StopSeatSession(_ context.Context, session domain.StoppingSession) error {
	store.stopped, store.stopping = append(store.stopped, session.SessionID), nil
	return nil
}

func (store *memoryStore) ListOpenRequests(_ context.Context, _, threadIDs []int64) ([]domain.SeatWorkRequest, error) {
	return slices.DeleteFunc(slices.Clone(store.work.Requests), func(request domain.SeatWorkRequest) bool {
		return threadIDs != nil && !slices.Contains(threadIDs, request.ThreadID)
	}), nil
}

func (store *memoryStore) ListOpenedThreads(context.Context, int64, domain.SeatKey) ([]domain.SeatWorkThread, error) {
	return store.work.Threads, nil
}

func (store *memoryStore) ListRequestReaders(context.Context, []int64, []int64) (map[int64][]int64, error) {
	return store.readers, nil
}

func (store *memoryStore) PassRequests(_ context.Context, pass domain.SeatRequestPass, _ time.Time) ([]int64, error) {
	if store.passed == nil {
		store.passed = map[int64][]int64{}
	}
	passed := slices.DeleteFunc(slices.Clone(pass.MessageIDs), func(messageID int64) bool { return messageID == unreadableRequest })
	store.passed[pass.ToSession] = append(store.passed[pass.ToSession], passed...)
	return passed, nil
}

func (store *threadStore) CloseStandingThreads(_ context.Context, threadIDs []int64, line string, _ time.Time) error {
	for _, threadID := range threadIDs {
		store.opened[threadID-1].isClosed = true
		store.opened[threadID-1].closedLine = line
	}
	return nil
}

func (store *threadStore) LeaveStandingThread(_ context.Context, threadID int64, sessionIDs []int64, _ time.Time) error {
	opened := store.opened[threadID-1]
	opened.entered = slices.DeleteFunc(opened.entered, func(session int64) bool { return slices.Contains(sessionIDs, session) })
	opened.left = append(opened.left, sessionIDs...)
	return nil
}

func (store *threadStore) RewriteStandingThread(_ context.Context, threadID int64, text domain.PlanThreadText, _ time.Time) error {
	thread := store.opened[threadID-1]
	if text.Name != nil {
		thread.rewritten = append(thread.rewritten, strings.TrimSpace(*text.Name))
	}
	if text.Goal != nil {
		thread.rewritten = append(thread.rewritten, strings.TrimSpace(*text.Goal))
	}
	return nil
}
