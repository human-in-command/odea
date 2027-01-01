package domain

import "testing"

func TestAStandingThreadLetsInWhoItsPlanNames(t *testing.T) {
	plan := StructurePlan{Threads: []PlanThread{
		{Key: "daily", Participants: []PlanParticipant{
			{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantMayEnter}, {Party: PlanPartySeat, Seat: "lead", Entry: PlanParticipantPresent},
		}},
		{Key: "open", Participants: []PlanParticipant{{Party: PlanPartyOwnerAgents, Entry: PlanParticipantMayEnter}, {Party: PlanPartyOutside, Entry: PlanParticipantMayEnter}}},
	}}
	agent := Actor{Kind: ActorSession, UserID: 1, SessionID: 5}
	for name, tc := range map[string]struct {
		actor Actor
		key   PlanThreadKey
		held  SeatKey
		want  bool
	}{
		"a seat that may enter":                  {agent, "daily", "desk", true},
		"a seat that is present":                 {agent, "daily", "lead", true},
		"a seat that is not named":               {agent, "daily", "night", false},
		"an agent without a seat":                {agent, "daily", "", false},
		"another agent of the owner":             {agent, "open", "", true},
		"a seat where the other agents may":      {agent, "open", "desk", false},
		"another account, even where outside is": {Actor{Kind: ActorSession, UserID: 2, SessionID: 6}, "open", "", false},
		"the owner":                              {Actor{Kind: ActorOperator, UserID: 1}, "open", "", false},
		"a thread out of the plan":               {agent, "gone", "desk", false},
	} {
		entry := PlanThreadEntry{OwnerUserID: 1, Plan: plan, Key: tc.key, HeldSeat: tc.held}
		if got := entry.LetsIn(tc.actor); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
