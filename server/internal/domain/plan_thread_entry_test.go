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
		entry := PlanThreadEntry{OwnerUserID: 1, Plan: plan, Kind: StructureObjectThread, Key: tc.key, HeldSeat: tc.held}
		if got := entry.LetsIn(tc.actor); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestAThreadOfATemplateLetsInOneSessionOfEachNamedSeat(t *testing.T) {
	named := []PlanParticipant{{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantMayEnter}, {Party: PlanPartyOwnerAgents, Entry: PlanParticipantMayEnter}}
	entry := PlanThreadEntry{
		OwnerUserID: 1, Kind: StructureObjectTemplate, Key: "incident", HeldSeat: "desk",
		Plan: StructurePlan{Templates: []PlanThread{{Key: "incident", Participants: named}}},
	}
	for name, tried := range map[string]struct {
		change func(*PlanThreadEntry)
		want   bool
	}{
		"a seat that the template names":      {func(*PlanThreadEntry) {}, true},
		"another agent of the owner":          {func(entry *PlanThreadEntry) { entry.HeldSeat = "" }, true},
		"a seat that it does not name":        {func(entry *PlanThreadEntry) { entry.HeldSeat = "night" }, false},
		"a second session of a seat":          {func(entry *PlanThreadEntry) { entry.HasColleague = true }, false},
		"a seat taken out of the template":    {func(entry *PlanThreadEntry) { entry.Plan.Templates = []PlanThread{{Key: "incident"}} }, false},
		"a template taken out of the plan":    {func(entry *PlanThreadEntry) { entry.Plan.Templates = nil }, false},
		"a standing thread with the same key": {func(entry *PlanThreadEntry) { entry.Plan.Threads, entry.Plan.Templates = entry.Plan.Templates, nil }, false},
	} {
		changed := entry
		tried.change(&changed)
		if got := changed.LetsIn(Actor{Kind: ActorSession, UserID: 1, SessionID: 5}); got != tried.want {
			t.Errorf("%s: %v, want %v", name, got, tried.want)
		}
	}
}
