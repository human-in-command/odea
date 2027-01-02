package structures

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type heldPlace struct {
	seat      domain.SeatKey
	crewID    int64
	placement domain.SeatPlacement
}

func (store *memoryStore) GetSessionSeat(_ context.Context, ownerUserID, sessionID int64) (domain.SeatKey, int64, error) {
	if store.sessions[sessionID] != ownerUserID {
		return "", 0, nil
	}
	place := store.places[sessionID]
	return place.seat, place.crewID, nil
}

func (store *memoryStore) HoldSeat(_ context.Context, ownerUserID, crewID int64, seat domain.SeatKey, sessionID int64, placement domain.SeatPlacement, _ time.Time) (int64, error) {
	switch {
	case store.sessions[sessionID] != ownerUserID:
		return 0, domain.ErrNotFound
	case slices.Contains(store.liaisons, sessionID):
		return 0, domain.ErrSeatForLiaison
	}
	store.places[sessionID] = heldPlace{seat: seat, crewID: crewID, placement: placement}
	return sessionID, nil
}

func installedCrew(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	service, store := newBench()
	structure := created(t, service, alice, twoSeatDraft("Greet for {name}."))
	if _, err := service.Install(context.Background(), alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.sessions[51], store.sessions[52], store.sessions[60] = alice.UserID, alice.UserID, bob.UserID
	return service, store
}

func TestTheOwnerPlacesARunningSessionWhichGetsItsBrief(t *testing.T) {
	service, store := installedCrew(t)
	view, err := service.Place(context.Background(), alice, 1, "desk", 51)
	if err != nil || view.Record.ID != 1 {
		t.Fatalf("place: %+v, %v", view.Record, err)
	}
	if store.places[51] != (heldPlace{seat: "desk", crewID: 1, placement: domain.SeatPlacement{ByOwner: true}}) {
		t.Errorf("held = %+v", store.places[51])
	}
	for _, part := range []string{"Alice placed you in a seat", `Your seat: "Front desk", in the crew "Shop"`, "Greet for Shop.", "The limits of your seat:"} {
		if !strings.Contains(store.told[51], part) {
			t.Errorf("the session is not told %q: %s", part, store.told[51])
		}
	}
}

func TestPlacingASessionIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		actor   domain.Actor
		crewID  int64
		seat    domain.SeatKey
		session int64
		code    apiv3.RefusalCode
		says    string
	}{
		"an agent":                   {helper, 1, "billing", 52, apiv3.CodeAccessDenied, "owner"},
		"an agent placing itself":    {helper, 1, "desk", helper.SessionID, apiv3.CodeAccessDenied, "owner"},
		"a guest":                    {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, 1, "billing", 52, apiv3.CodeAccessDenied, "owner"},
		"a seat out of the plan":     {alice, 1, "gone", 52, apiv3.CodeNotFound, `no seat "gone"`},
		"a session already seated":   {alice, 1, "billing", 51, apiv3.CodeAlreadyTaken, `holds the seat "Front desk" of the crew "Shop"`},
		"a session of another owner": {alice, 1, "billing", 60, apiv3.CodeNotFound, "No running session"},
		"a liaison session":          {alice, 1, "billing", 52, apiv3.CodeAlreadyLiaison, "liaison"},
	} {
		service, store := installedCrew(t)
		if _, err := service.Place(context.Background(), alice, 1, "desk", 51); err != nil {
			t.Fatalf("seat the first session: %v", err)
		}
		if name == "a liaison session" {
			store.liaisons = []int64{52}
		}
		told := len(store.told)
		_, err := service.Place(context.Background(), tc.actor, tc.crewID, tc.seat, tc.session)
		wantRefusal(t, name, err, tc.code)
		if err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v, want it to say %s", name, err, tc.says)
		}
		if len(store.places) != 1 || len(store.told) != told {
			t.Errorf("%s: something was written: %+v", name, store.places)
		}
	}
}

func TestTheCrewOfAnotherAccountIsNotFound(t *testing.T) {
	service, store := installedCrew(t)
	_, err := service.Place(context.Background(), bob, 1, "desk", 60)
	if !errors.Is(err, domain.ErrNotFound) || len(store.places) != 0 {
		t.Errorf("err = %v, places = %+v", err, store.places)
	}
}

func TestTheScreensAreToldWhenASessionIsPlaced(t *testing.T) {
	service, store := installedCrew(t)
	store.signals = nil
	if _, err := service.Place(context.Background(), alice, 1, "gone", 51); err == nil || len(store.signals) != 0 {
		t.Errorf("refused: %v, signals %v", err, store.signals)
	}
	if _, err := service.Place(context.Background(), alice, 1, "desk", 51); err != nil {
		t.Fatalf("place: %v", err)
	}
	if !slices.Equal(store.signals, []string{"user_1 structures.changed"}) {
		t.Errorf("signals = %v", store.signals)
	}
}
