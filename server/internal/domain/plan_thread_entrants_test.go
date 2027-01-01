package domain

import (
	"slices"
	"testing"
)

func TestOnlyTheNewlyPresentEnterAKeptThread(t *testing.T) {
	plan := func(participants ...PlanParticipant) StructurePlan {
		return StructurePlan{Threads: []PlanThread{{Key: "daily", Participants: participants}}}
	}
	owner := PlanParticipant{Party: PlanPartyOwner, Entry: PlanParticipantPresent}
	desk := PlanParticipant{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantPresent}
	night := PlanParticipant{Party: PlanPartySeat, Seat: "night", Entry: PlanParticipantPresent}
	mayEnter := PlanParticipant{Party: PlanPartySeat, Seat: "night", Entry: PlanParticipantMayEnter}
	for name, tc := range map[string]struct {
		former, next StructurePlan
		seats        []SeatKey
		owner        bool
	}{
		"nothing changed":              {plan(owner, desk), plan(owner, desk), nil, false},
		"a seat added":                 {plan(desk), plan(desk, night), []SeatKey{"night"}, false},
		"a seat that only may enter":   {plan(desk), plan(desk, mayEnter), nil, false},
		"a seat that may enter before": {plan(desk, mayEnter), plan(desk, night), []SeatKey{"night"}, false},
		"the owner added":              {plan(desk), plan(desk, owner), nil, true},
		"the owner withdrawn":          {plan(desk, owner), plan(desk), nil, false},
	} {
		if got := tc.next.EntrantsSince(tc.former, "daily"); !slices.Equal(got.Seats, tc.seats) || got.Owner != tc.owner {
			t.Errorf("%s: %+v, want %v and owner %v", name, got, tc.seats, tc.owner)
		}
	}
}
