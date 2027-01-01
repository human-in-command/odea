package launch

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	launchports "odea/server/internal/ports/launch"
)

type lateSeats struct {
	launchports.SeatRepository
	arrival domain.SeatArrival
	asked   int
	entered int
	lines   map[int64]string
}

func (f *lateSeats) SeatLaunchedSession(context.Context, int64, int64, time.Time) (domain.SeatArrival, error) {
	f.asked++
	return f.arrival, nil
}

func (f *lateSeats) EnterSeatThreads(context.Context, int64, time.Time) error {
	f.entered++
	return nil
}

func (f *lateSeats) SignalCurrentRelay(_ context.Context, sessionID int64, line string, _ time.Time) error {
	f.lines[sessionID] = line
	return nil
}

type lateActions struct {
	launchports.ActionRepository
	act domain.Action
}

func (f lateActions) GetActionByID(context.Context, int64) (domain.Action, error) { return f.act, nil }

func (f lateActions) GetActionOwnership(context.Context, int64) (int64, int64, error) {
	return 3, 7, nil
}

func TestLateSessionIsToldWhereItStands(t *testing.T) {
	launcher, action := int64(5), int64(9)
	for _, tc := range []struct {
		name    string
		machine int64
		state   string
		result  string
		lost    bool
		asked   int
		told    int
	}{
		{"its place is taken", 3, domain.ActionStateFailed, `{"expired":true}`, true, 1, 2},
		{"its place is still free", 3, domain.ActionStateFailed, `{"expired":true}`, false, 1, 0},
		{"the launch failed for another reason", 3, domain.ActionStateFailed, `{"detail":"refused"}`, true, 0, 0},
		{"the launch was cancelled", 3, domain.ActionStateCancelled, `{"expired":true}`, true, 0, 0},
		{"the launch of another machine", 4, domain.ActionStateFailed, `{"expired":true}`, true, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seats := &lateSeats{arrival: domain.SeatArrival{SeatName: "Front desk", Lost: tc.lost}, lines: map[int64]string{}}
			service := &Service{
				tx: spawnCatalogTestTx{}, clock: ports.NewFakeClock(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)),
				stores: Stores{Seats: seats, Actions: lateActions{act: domain.Action{
					ID: action, Type: domain.ActionTypeSessionSpawn, State: tc.state, Result: []byte(tc.result), RequesterSessionID: &launcher,
				}}},
			}
			session := domain.SessionDetail{Session: domain.Session{ID: 12, Code: "abcde"}, AgentName: "builder", MachineName: "box"}
			if err := service.AttachDeclaredSession(context.Background(), tc.machine, session, &action); err != nil {
				t.Fatalf("attach: %v", err)
			}
			if seats.asked != tc.asked || seats.entered != tc.asked || len(seats.lines) != tc.told {
				t.Fatalf("asked %d times, told %v", seats.asked, seats.lines)
			}
			if tc.told == 0 {
				return
			}
			if line := seats.lines[12]; !strings.Contains(line, "You hold no seat") || !strings.Contains(line, "Front desk") {
				t.Errorf("the session reads %q", line)
			}
			if line := seats.lines[launcher]; !strings.Contains(line, "#abcde") || !strings.Contains(line, "it holds no seat") {
				t.Errorf("the launcher reads %q", line)
			}
		})
	}
}
