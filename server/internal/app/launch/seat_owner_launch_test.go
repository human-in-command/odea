package launch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

var seatOwner = domain.Actor{Kind: domain.ActorOperator, UserID: 3}

func TestTheOwnerLaunchesIntoASeat(t *testing.T) {
	seats := &askedSeats{}
	service := &Service{stores: Stores{Seats: seats}}
	asked := LaunchSessionInput{CrewID: 4, Seat: " desk "}
	if err := service.checkOwnerSeat(context.Background(), seatOwner, asked); err != nil {
		t.Fatalf("check: %v", err)
	}
	hold, err := service.reserveLaunchedSeatInTx(context.Background(), launchCreationInput{actor: seatOwner, in: asked, level: domain.CognitiveLevelBasic}, 9)
	want := domain.SeatLaunch{ActionID: 9, OwnerUserID: 3, CrewID: 4, Seat: "desk"}
	if err != nil || hold == nil || len(seats.launches) != 1 || seats.launches[0] != want {
		t.Errorf("hold %+v, %v, asked %+v", hold, err, seats.launches)
	}
	if len(seats.checked) != 1 || seats.checked[0] != (domain.SeatLaunch{OwnerUserID: 3, CrewID: 4, Seat: "desk"}) {
		t.Errorf("checked %+v", seats.checked)
	}
}

func TestALaunchIntoASeatOfACrewIsRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		actor   domain.Actor
		refusal error
		checked int
		says    string
	}{
		"an agent":               {domain.Actor{Kind: domain.ActorSession, UserID: 3, SessionID: 5}, nil, 0, "Only the owner"},
		"a guest":                {domain.Actor{Kind: domain.ActorGateway, UserID: 3}, nil, 0, "Only the owner"},
		"the crew of another":    {seatOwner, domain.ErrNotFound, 1, domain.ErrNotFound.Error()},
		"a seat out of the plan": {seatOwner, domain.ErrSeatNotPlanned, 1, `no seat "desk"`},
	} {
		seats := &askedSeats{refusal: tc.refusal}
		service := &Service{stores: Stores{Seats: seats}}
		err := service.checkOwnerSeat(context.Background(), tc.actor, LaunchSessionInput{CrewID: 4, Seat: "desk"})
		if err == nil || !strings.Contains(err.Error(), tc.says) || len(seats.checked) != tc.checked {
			t.Errorf("%s: %v, checked %+v", name, err, seats.checked)
		}
	}
	service := &Service{stores: Stores{Seats: &askedSeats{refusal: domain.ErrSeatNotPlanned}}}
	var refusal *domain.Refusal
	_, err := service.reserveLaunchedSeatInTx(context.Background(), launchCreationInput{actor: seatOwner, in: LaunchSessionInput{CrewID: 4, Seat: "desk"}}, 9)
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeNotFound {
		t.Errorf("a plan changed meanwhile: %v", err)
	}
}

type stubOwnerSeatReader struct {
	seat  domain.Seat
	err   error
	calls int
}

func (s *stubOwnerSeatReader) ReadOwnerSeat(_ context.Context, _ domain.SeatLaunch) (domain.Seat, error) {
	s.calls++
	return s.seat, s.err
}

func TestResolveOwnerSeatRoleDefaultsWhenBlankAndPreservesExplicit(t *testing.T) {
	reader := &stubOwnerSeatReader{seat: domain.Seat{Key: "desk", Name: "Front desk"}}
	service := &Service{stores: Stores{OwnerSeats: reader}}

	got, err := service.resolveOwnerSeatRole(context.Background(), seatOwner, LaunchSessionInput{CrewID: 4, Seat: "desk", Role: "   "})
	if err != nil {
		t.Fatalf("blank role: %v", err)
	}
	if got.Role != "Front desk" || reader.calls != 1 {
		t.Errorf("blank role: got %q (calls=%d), want %q (calls=1)", got.Role, reader.calls, "Front desk")
	}

	got, err = service.resolveOwnerSeatRole(context.Background(), seatOwner, LaunchSessionInput{CrewID: 4, Seat: "desk", Role: "Custom role"})
	if err != nil {
		t.Fatalf("explicit role: %v", err)
	}
	if got.Role != "Custom role" || reader.calls != 1 {
		t.Errorf("explicit role: got %q (calls=%d), want %q (calls=1)", got.Role, reader.calls, "Custom role")
	}
}

func TestMachineRequiredKeepsSeat(t *testing.T) {
	service := &Service{}
	_, _, _, err := service.launchResolveLevelAndMachine(
		context.Background(),
		domain.Actor{Kind: domain.ActorSession, UserID: 3, SessionID: 5},
		LaunchSessionInput{Role: "Dev", Seat: "desk", Level: string(domain.CognitiveLevelStandard)},
		launchPrepared{},
		launchRefusalContext{},
	)
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeMachineRequired {
		t.Fatalf("got %v, want machine_required refusal", err)
	}
	if !strings.Contains(refusal.WhatToDo, "--seat desk") {
		t.Errorf("what_to_do = %q, want --seat desk", refusal.WhatToDo)
	}
}
