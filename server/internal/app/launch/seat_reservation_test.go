package launch

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

type askedSeats struct {
	launchports.SeatRepository
	launches []domain.SeatLaunch
	checked  []domain.SeatLaunch
	refusal  error
}

func (f *askedSeats) CheckLaunchedSeat(_ context.Context, launch domain.SeatLaunch) error {
	f.checked = append(f.checked, launch)
	return f.refusal
}

func (f *askedSeats) ReserveLaunchedSeat(_ context.Context, launch domain.SeatLaunch, _ time.Time) (*domain.LaunchedSeat, error) {
	f.launches = append(f.launches, launch)
	return &domain.LaunchedSeat{SeatHold: domain.SeatHold{Seat: launch.Seat}}, f.refusal
}

func TestOnlyASessionLaunchesIntoASeat(t *testing.T) {
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  *domain.SeatLaunch
	}{
		"a session": {
			domain.Actor{Kind: domain.ActorSession, SessionID: 5},
			&domain.SeatLaunch{ActionID: 9, LauncherSessionID: 5, Seat: "desk"},
		},
		"the owner": {domain.Actor{Kind: domain.ActorOperator}, nil},
	} {
		seats := &askedSeats{}
		service := &Service{stores: Stores{Seats: seats}}
		hold, err := service.reserveLaunchedSeatInTx(context.Background(), launchCreationInput{
			actor: tc.actor, in: LaunchSessionInput{Seat: " desk "}, level: domain.CognitiveLevelBasic,
		}, 9)
		if err != nil || (hold == nil) != (tc.want == nil) || (tc.want == nil) != (len(seats.launches) == 0) {
			t.Errorf("%s: %+v, %v, asked %+v", name, hold, err, seats.launches)
			continue
		}
		if tc.want != nil && seats.launches[0] != *tc.want {
			t.Errorf("%s: asked %+v, want %+v", name, seats.launches[0], *tc.want)
		}
	}
}

func TestASeatIsRefusedBeforeAnythingIsCreated(t *testing.T) {
	session := domain.Actor{Kind: domain.ActorSession, SessionID: 5}
	for name, tc := range map[string]struct {
		actor   domain.Actor
		asked   string
		refusal error
		checked int
		refused bool
	}{
		"a seat out of the plan":  {session, " desk ", domain.ErrSeatNotPlanned, 1, true},
		"a seat that takes it":    {session, "desk", nil, 1, false},
		"no seat named":           {session, " ", domain.ErrSeatNotPlanned, 0, false},
		"a launch from the owner": {domain.Actor{Kind: domain.ActorOperator}, "desk", domain.ErrSeatNotPlanned, 0, false},
	} {
		seats := &askedSeats{refusal: tc.refusal}
		service := &Service{stores: Stores{Seats: seats}}
		err := service.checkLaunchedSeat(context.Background(), tc.actor, tc.asked)
		var refusal *domain.Refusal
		if len(seats.checked) != tc.checked || errors.As(err, &refusal) != tc.refused || (err != nil) != tc.refused {
			t.Errorf("%s: %v, checked %+v", name, err, seats.checked)
		}
		if tc.checked == 1 && seats.checked[0] != (domain.SeatLaunch{LauncherSessionID: 5, Seat: "desk"}) {
			t.Errorf("%s: checked %+v", name, seats.checked[0])
		}
	}
	seats := &askedSeats{refusal: domain.ErrSeatNotPlanned}
	service := &Service{stores: Stores{Seats: seats}}
	var refusal *domain.Refusal
	if _, err := service.reserveLaunchedSeatInTx(context.Background(), launchCreationInput{actor: session, in: LaunchSessionInput{Seat: "desk"}}, 9); !errors.As(err, &refusal) {
		t.Errorf("a plan changed meanwhile: %v, want a refusal", err)
	}
}

type recordedOpeningRule struct {
	asked []domain.AskedGesture
}

func (rule *recordedOpeningRule) ObserveGesture(_ context.Context, asked domain.AskedGesture) error {
	rule.asked = append(rule.asked, asked)
	return nil
}

func (rule *recordedOpeningRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func (rule *recordedOpeningRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, _ domain.KeptGesture) error {
	return stopped.WithoutAgreement()
}

func TestOpeningLaunchForwardsResolvedLevelToTheRule(t *testing.T) {
	rule := &recordedOpeningRule{}
	service := &Service{gestures: rule}
	actor := domain.Actor{Kind: domain.ActorSession, AgentID: 3, SessionID: 5}
	if err := service.observeOpeningLaunch(context.Background(), actor, LaunchSessionInput{Seat: " desk "}, domain.CognitiveLevelStandard); err != nil {
		t.Fatalf("observeOpeningLaunch: %v", err)
	}
	if len(rule.asked) != 1 || rule.asked[0].Seat != "desk" || !rule.asked[0].OpensThread || rule.asked[0].Run.Level != domain.CognitiveLevelStandard {
		t.Errorf("asked = %+v, want seat desk, OpensThread, level standard", rule.asked)
	}
}
