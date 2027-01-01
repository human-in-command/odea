package domain

import (
	"strings"
	"testing"
	"time"
)

func addressedOpener(asked SeatKey, seated map[SeatKey][]SeatedSession) SeatedOpener {
	outside := &SeatThreadOpening{
		Total: &PlanCount{Unlimited: true}, OnRequestOf: []SeatThreadRequester{SeatThreadForOutside}, Templates: []SeatThreadTemplate{{Template: "question"}},
	}
	return SeatedOpener{Crew: Crew{ID: 9, Name: "Shop"}, OwnerUserID: 4, Seat: asked, Seated: seated, Version: StructureVersion{Number: 2, Plan: StructurePlan{
		Seats: []Seat{
			{Key: "desk", Name: "Desk", Above: "lead", OpensThreads: outside},
			{Key: "lead", Name: "Lead", Above: "top"},
			{Key: "top", Name: "Top", OpensThreads: outside},
		},
		Templates: []PlanThread{{Key: "question", Participants: []PlanParticipant{{Party: PlanPartyOutside}}}},
	}}}
}

func TestTheAddressOfASeatReachesWhoHoldsItOrASeatAbove(t *testing.T) {
	since := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	lead, top := []SeatedSession{{SessionID: 7, Since: since}}, []SeatedSession{{SessionID: 8, Since: since}}
	cases := []struct {
		name   string
		party  PlanParty
		seated map[SeatKey][]SeatedSession
		want   int64
	}{
		{"the fewest open requests, then the oldest", PlanPartyOutside, map[SeatKey][]SeatedSession{"desk": {
			{SessionID: 1, OpenRequests: 2, Since: since}, {SessionID: 2, Since: since.Add(time.Hour)}, {SessionID: 3, Since: since},
		}}, 3},
		{"another agent of the owner climbs to a closed seat", PlanPartyOwnerAgents, map[SeatKey][]SeatedSession{"lead": lead, "top": top}, 7},
		{"the outside goes past a closed seat", PlanPartyOutside, map[SeatKey][]SeatedSession{"lead": lead, "top": top}, 8},
		{"the outside never stops at a closed seat", PlanPartyOutside, map[SeatKey][]SeatedSession{"lead": lead}, 0},
		{"nobody up to the top", PlanPartyOwnerAgents, nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := addressedOpener("desk", tc.seated).receiverFor(tc.party); got.SessionID != tc.want {
				t.Errorf("session %d receives, want %d", got.SessionID, tc.want)
			}
		})
	}
}

func TestAnAddressOpensAThreadFromTheTemplateOfItsSeat(t *testing.T) {
	seated := map[SeatKey][]SeatedSession{"lead": {{SessionID: 7}}, "top": {{SessionID: 8}}}
	opening, err := addressedOpener("desk", seated).OpenAtSeat(PlanPartyOutside, "Check a refund", time.Time{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if opening.Origin.Key != "question" || opening.Origin.OpenedBy != "desk" || !opening.IsForOutside || len(opening.Entering) != 1 || opening.Entering[0].SessionID != 8 {
		t.Errorf("opening = %+v, want the thread of the desk with the top", opening)
	}
	top, err := addressedOpener("top", seated).OpenAtSeat(PlanPartyOwnerAgents, "", time.Time{})
	if err != nil || top.Origin.Key != "" || top.Entering[0].SessionID != 8 {
		t.Errorf("the other agents reach the top with %+v, %v", top, err)
	}
	for _, closed := range []SeatKey{"lead", "nowhere"} {
		_, err := addressedOpener(closed, seated).OpenAtSeat(PlanPartyOutside, "Check a refund", time.Time{})
		if err == nil || strings.Contains(err.Error(), string(closed)) {
			t.Errorf("seat %q answers %v, want a refusal that does not name it", closed, err)
		}
	}
}

func TestOpenSeatsForListsOnlySeatsOpenToTheAudience(t *testing.T) {
	plan := addressedOpener("desk", nil).Version.Plan
	outside := OpenSeatsFor(9, "Support", "Keep the desk", plan, PlanPartyOutside)
	if len(outside) != 2 || outside[0].Address != "crew:9/desk" || outside[0].CrewName != "Support" || outside[0].StructurePurpose != "" {
		t.Errorf("the outside is shown %+v, want the desk and the top without the purpose", outside)
	}
	agents := OpenSeatsFor(9, "Support", "Keep the desk", plan, PlanPartyOwnerAgents)
	if len(agents) != 1 || agents[0].Seat != "top" || agents[0].StructurePurpose != "Keep the desk" {
		t.Errorf("the other agents are shown %+v, want the top", agents)
	}
}
