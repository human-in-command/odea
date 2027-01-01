package domain

import "testing"

func TestASeatHeldByTwoIsWokenInItsName(t *testing.T) {
	plan := StructurePlan{Threads: []PlanThread{{Key: "daily", Participants: []PlanParticipant{
		{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantPresent, WokenByAll: true},
		{Party: PlanPartySeat, Seat: "night", Entry: PlanParticipantPresent},
	}}}}
	plan.Templates = plan.Threads
	daily := CrewParticipation{Kind: StructureObjectThread, Key: "daily", IsOfOwner: true}
	with := func(change func(*CrewParticipation)) CrewParticipation {
		changed := daily
		change(&changed)
		return changed
	}
	desk := with(func(held *CrewParticipation) { held.Seat = "desk" })
	for name, tried := range map[string]struct {
		participation CrewParticipation
		sessions      int
		want          SeatWake
	}{
		"alone in the seat":           {desk, 1, SeatWake{ByAll: true}},
		"two in the seat":             {desk, 2, SeatWake{ForSeat: true}},
		"two in a seat left asleep":   {with(func(held *CrewParticipation) { held.Seat = "night" }), 2, SeatWake{}},
		"two in the seat, a template": {with(func(held *CrewParticipation) { held.Kind, held.Seat = StructureObjectTemplate, "desk" }), 2, SeatWake{ByAll: true}},
		"two agents without a seat":   {daily, 2, SeatWake{ByAll: true}},
	} {
		if got := plan.WakeOf(tried.participation, tried.sessions); got != tried.want {
			t.Errorf("%s: %+v, want %+v", name, got, tried.want)
		}
	}
}
