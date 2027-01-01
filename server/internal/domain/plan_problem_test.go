package domain

import (
	"reflect"
	"testing"
)

func TestAPlanProblemNamesEveryKeyItCites(t *testing.T) {
	daily := func(structure *Structure) *PlanThread { return &structure.Plan.Threads[1] }
	for name, tc := range map[string]struct {
		spoil func(*Structure)
		id    string
		want  PlanProblem
	}{
		"two top seats": {
			func(structure *Structure) { seatAt(structure, 1).Above = "" }, "billing",
			PlanProblem{Code: PlanProblemTwoTopSeats, OtherSeats: []SeatKey{"desk"}},
		},
		"loop": {
			func(structure *Structure) {
				structure.Plan.Seats = append(structure.Plan.Seats, planSeat("legal", "audit", 1), planSeat("audit", "legal", 1))
			}, "legal",
			PlanProblem{Code: PlanProblemSeatLoop, OtherSeats: []SeatKey{"audit"}},
		},
		"apart from the seat above": {
			func(structure *Structure) { structure.Plan.Threads = structure.Plan.Threads[:1] }, "billing",
			PlanProblem{Code: PlanProblemSeatApartFromSeatAbove, OtherSeats: []SeatKey{"desk"}},
		},
		"apart from the owner": {
			func(structure *Structure) { structure.Plan.Threads = structure.Plan.Threads[1:] }, "desk",
			PlanProblem{Code: PlanProblemSeatApartFromOwner},
		},
		"unknown template": {
			func(structure *Structure) { structure.Plan.Templates = nil }, "billing",
			PlanProblem{Code: PlanProblemOpeningTemplateUnknown, OtherThreads: []PlanThreadKey{"invoice"}},
		},
		"wake-up naming a seat twice": {
			func(structure *Structure) { daily(structure).Wakeups[0].Seats = []SeatKey{"billing", "billing"} }, "daily",
			PlanProblem{Code: PlanProblemWakeupSeatRepeated, OtherSeats: []SeatKey{"billing"}},
		},
		"answer awaited twice": {
			func(structure *Structure) { structure.Plan.Templates[0].End.Seats = []SeatKey{"desk", "desk"} }, "invoice",
			PlanProblem{Code: PlanProblemEndSeatRepeated, OtherSeats: []SeatKey{"desk"}},
		},
		"participant without its seat": {
			func(structure *Structure) { structure.Plan.Templates[0].Participants[1].Seat = "" }, "invoice",
			PlanProblem{Code: PlanProblemParticipantSeatUnknown, OtherSeats: []SeatKey{}},
		},
	} {
		structure := supportStructure()
		tc.spoil(&structure)
		refusal := ValidateStructure(structure)
		if refusal == nil || refusal.ID != tc.id {
			t.Errorf("%s: refusal = %+v, want it about %q", name, refusal, tc.id)
			continue
		}
		if problem, _ := refusal.PlanProblem(); !reflect.DeepEqual(problem, tc.want) {
			t.Errorf("%s: problem = %+v, want %+v", name, problem, tc.want)
		}
	}
}
