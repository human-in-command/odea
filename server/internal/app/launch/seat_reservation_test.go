package launch

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

type askedSeats struct {
	launchports.SeatRepository
	launches []domain.SeatLaunch
}

func (f *askedSeats) ReserveLaunchedSeat(_ context.Context, launch domain.SeatLaunch, _ time.Time) (*domain.SeatHold, error) {
	f.launches = append(f.launches, launch)
	return &domain.SeatHold{Seat: launch.Seat}, nil
}

func TestOnlyASessionLaunchesIntoASeat(t *testing.T) {
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  *domain.SeatLaunch
	}{
		"a session": {
			domain.Actor{Kind: domain.ActorSession, SessionID: 5},
			&domain.SeatLaunch{ActionID: 9, LauncherSessionID: 5, Seat: "desk", Level: domain.CognitiveLevelBasic},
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
