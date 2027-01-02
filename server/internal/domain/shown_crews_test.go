package domain

import "testing"

func TestTheOverviewShowsTheCrewsAndSeatsTheReaderMaySee(t *testing.T) {
	crews := []ThreadCrew{{
		CrewID:    3,
		Audience:  CrewAudience{OwnerUserID: 1},
		ThreadIDs: []int64{10, 11},
		Plan:      StructurePlan{Seats: []Seat{{Key: "desk", Name: "Front desk"}}},
		HeldSeats: map[int64]SeatKey{5: "desk", 6: "gone"},
	}}
	byThread, seats := ShowCrews(Actor{Kind: ActorOperator, UserID: 1}, crews)
	if len(byThread) != 2 || byThread[10].CrewID != 3 {
		t.Errorf("the owner sees the threads %+v", byThread)
	}
	if len(seats) != 1 || seats[5].Name != "Front desk" {
		t.Errorf("the owner sees the seats %+v", seats)
	}
	otherThreads, otherSeats := ShowCrews(Actor{Kind: ActorOperator, UserID: 2}, crews)
	if len(otherThreads) != 0 || len(otherSeats) != 0 {
		t.Errorf("another account sees %+v, %+v", otherThreads, otherSeats)
	}
}
