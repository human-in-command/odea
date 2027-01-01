package domain

import "testing"

func TestThePlanSaysWhoIsWokenByEveryMessage(t *testing.T) {
	named := []PlanThread{{Key: "daily", Participants: []PlanParticipant{
		{Party: PlanPartySeat, Seat: "desk", Entry: PlanParticipantPresent, WokenByAll: true},
		{Party: PlanPartySeat, Seat: "night", Entry: PlanParticipantPresent},
		{Party: PlanPartySeat, Seat: "lead", Entry: PlanParticipantMayEnter},
		{Party: PlanPartyOwnerAgents, Entry: PlanParticipantMayEnter},
		{Party: PlanPartyOutside, Entry: PlanParticipantMayEnter},
	}}}
	quietOutside := []PlanThread{{Key: "daily", Participants: named[0].Participants[4:]}}
	for name, tried := range map[string]struct {
		threads       []PlanThread
		participation CrewParticipation
		want          bool
	}{
		"a seat woken by everything":           {named, CrewParticipation{Key: "daily", Seat: "desk", IsOfOwner: true}, true},
		"a seat left asleep":                   {named, CrewParticipation{Key: "daily", Seat: "night", IsOfOwner: true}, false},
		"a seat left asleep that may enter":    {named, CrewParticipation{Key: "daily", Seat: "lead", IsOfOwner: true}, false},
		"a seat that the thread does not name": {named, CrewParticipation{Key: "daily", Seat: "other", IsOfOwner: true}, true},
		"another agent of the owner":           {named, CrewParticipation{Key: "daily", IsOfOwner: true}, false},
		"someone from outside":                 {named, CrewParticipation{Key: "daily"}, false},
		"other agents that are not named":      {quietOutside, CrewParticipation{Key: "daily", IsOfOwner: true}, true},
		"a thread out of the plan":             {named, CrewParticipation{Key: "gone", Seat: "night", IsOfOwner: true}, true},
		"no plan any more":                     {nil, CrewParticipation{Key: "daily", Seat: "night", IsOfOwner: true}, true},
	} {
		for kind, plan := range map[StructureObject]StructurePlan{
			StructureObjectThread: {Threads: tried.threads}, StructureObjectTemplate: {Templates: tried.threads},
		} {
			tried.participation.Kind = kind
			if got := plan.WakesByAll(tried.participation); got != tried.want {
				t.Errorf("%s, in a %s: %v, want %v", name, kind, got, tried.want)
			}
		}
	}
}
