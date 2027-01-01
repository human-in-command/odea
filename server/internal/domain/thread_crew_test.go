package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestOnlyTheOwnerAndTheCrewSeeTheSeatsOfAThread(t *testing.T) {
	seated := int64(5)
	reading := func(holdsSeat bool) *ThreadCrewReading {
		return &ThreadCrewReading{
			Crew: ThreadCrew{
				StructureID: 2, StructureName: "Support", CrewID: 3, CrewName: "Shop",
				Plan:      StructurePlan{Seats: []Seat{{Key: "desk", Name: "Front desk"}}},
				HeldSeats: map[int64]SeatKey{5: "desk", 6: "gone"},
			},
			Audience: CrewAudience{OwnerUserID: 1, HoldsSeat: holdsSeat},
		}
	}
	for name, reader := range map[string]struct {
		actor     Actor
		holdsSeat bool
		want      bool
	}{
		"the owner":                   {Actor{Kind: ActorOperator, UserID: 1}, false, true},
		"a session of the crew":       {Actor{Kind: ActorSession, UserID: 1, SessionID: 5}, true, true},
		"a session outside the crew":  {Actor{Kind: ActorSession, UserID: 1, SessionID: 7}, false, false},
		"another account":             {Actor{Kind: ActorOperator, UserID: 2}, false, false},
		"an agent of another account": {Actor{Kind: ActorSession, UserID: 2, SessionID: 5}, true, false},
		"a guest":                     {Actor{Kind: ActorGateway, UserID: 1}, true, false},
	} {
		shown := reading(reader.holdsSeat).ShownTo(reader.actor)
		structure, seat := shown.Shown(), shown.SeatShownFor(&seated)
		if (structure != nil) != reader.want || (seat != nil) != reader.want {
			t.Errorf("%s sees %+v and the seat %+v, want shown = %v", name, structure, seat, reader.want)
			continue
		}
		if reader.want && (*structure != apiv3.ThreadStructure{StructureID: 2, StructureName: "Support", CrewID: 3, CrewName: "Shop"} ||
			*seat != apiv3.ThreadStructureSeat{Key: "desk", Name: "Front desk"}) {
			t.Errorf("%s sees %+v and the seat %+v", name, structure, seat)
		}
	}
	var ordinary *ThreadCrewReading
	if shown := ordinary.ShownTo(Actor{Kind: ActorOperator, UserID: 1}); shown.Shown() != nil {
		t.Errorf("a thread without a structure shows %+v", shown)
	}
	crew := reading(false).Crew
	unseated, former := int64(7), int64(6)
	for name, sessionID := range map[string]*int64{"a person": nil, "a session without a seat": &unseated, "a seat the plan no longer has": &former} {
		if seat := crew.SeatShownFor(sessionID); seat != nil {
			t.Errorf("%s is shown with the seat %+v", name, seat)
		}
	}
}
