package domain

import "testing"

func TestTheOverviewShowsTheCrewsAndSeatsTheReaderMaySee(t *testing.T) {
	crews := []SeenCrew{{
		Audience:  CrewAudience{OwnerUserID: 1},
		ThreadIDs: []int64{10, 11},
		Crew: ThreadCrew{
			CrewID:    3,
			Plan:      StructurePlan{Seats: []Seat{{Key: "desk", Name: "Front desk"}}},
			HeldSeats: map[int64]SeatKey{5: "desk", 6: "gone"},
		},
	}}
	seen := ShowCrews(Actor{Kind: ActorOperator, UserID: 1}, crews)
	if len(seen.ByThread) != 2 || seen.ByThread[10].CrewID != 3 {
		t.Errorf("the owner sees the threads %+v", seen.ByThread)
	}
	if len(seen.SeatBySession) != 1 || seen.SeatBySession[5].Name != "Front desk" {
		t.Errorf("the owner sees the seats %+v", seen.SeatBySession)
	}
	other := ShowCrews(Actor{Kind: ActorOperator, UserID: 2}, crews)
	if len(other.ByThread) != 0 || len(other.SeatBySession) != 0 {
		t.Errorf("another account sees %+v", other)
	}
}
