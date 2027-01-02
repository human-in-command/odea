package domain

import (
	"slices"
	"testing"
)

func TestTheOpenerIsPlacedInTheLastPlanThatHasItsSeat(t *testing.T) {
	t.Parallel()
	origin := CrewThreadOrigin{OpenedBy: "billing", AboveOpener: []SeatKey{"former"}, End: PlanThreadEnd{Owner: true}}
	if origin.PlaceOpener(StructurePlan{}) || !slices.Equal(origin.AboveOpener, []SeatKey{"former"}) {
		t.Errorf("a plan without the seat changes %v", origin.AboveOpener)
	}
	plan := waitPlan()
	if !origin.PlaceOpener(plan) || !slices.Equal(origin.AboveOpener, plan.seatsAbove("billing")) || len(origin.AboveOpener) == 0 || !origin.End.Owner {
		t.Errorf("origin = %+v", origin)
	}
}
