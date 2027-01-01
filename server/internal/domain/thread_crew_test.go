package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestAThreadShowsItsCrewAndTheSeatsHeldNow(t *testing.T) {
	crew := ThreadCrew{
		StructureID: 2, StructureName: "Support", CrewID: 3, CrewName: "Shop",
		Plan:      StructurePlan{Seats: []Seat{{Key: "desk", Name: "Front desk"}}},
		HeldSeats: map[int64]SeatKey{5: "desk", 6: "gone"},
	}
	if shown := crew.Shown(); *shown != (apiv3.ThreadCrew{CrewID: 3, CrewName: "Shop", StructureID: 2, StructureName: "Support"}) {
		t.Errorf("the crew is shown as %+v", shown)
	}
	seated, unseated, former := int64(5), int64(7), int64(6)
	if seat := crew.SeatShownFor(&seated); seat == nil || *seat != (apiv3.ThreadStructureSeat{Key: "desk", Name: "Front desk"}) {
		t.Errorf("the seated session is shown with the seat %+v", seat)
	}
	for name, sessionID := range map[string]*int64{"a person": nil, "a session without a seat": &unseated, "a seat the plan no longer has": &former} {
		if seat := crew.SeatShownFor(sessionID); seat != nil {
			t.Errorf("%s is shown with the seat %+v", name, seat)
		}
	}
	var ordinary *ThreadCrew
	if ordinary.Shown() != nil || ordinary.SeatShownFor(&seated) != nil {
		t.Error("a thread without a crew shows one")
	}
}
