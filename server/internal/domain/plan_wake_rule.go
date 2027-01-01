package domain

import "slices"

type CrewParticipation struct {
	Kind      StructureObject
	Key       PlanThreadKey
	Seat      SeatKey
	IsOfOwner bool
}

func (participation CrewParticipation) member() CrewMember {
	switch {
	case !participation.IsOfOwner:
		return CrewMember{Party: PlanPartyOutside}
	case participation.Seat != "":
		return CrewMember{Party: PlanPartySeat, Seat: participation.Seat}
	default:
		return CrewMember{Party: PlanPartyOwnerAgents}
	}
}

func (plan StructurePlan) WakesByAll(participation CrewParticipation) bool {
	threads := plan.Threads
	if participation.Kind == StructureObjectTemplate {
		threads = plan.Templates
	}
	member := participation.member()
	return !slices.ContainsFunc(findPlanThread(threads, participation.Key).Participants, func(named PlanParticipant) bool {
		return named.Party == member.Party && named.Seat == member.Seat && !named.WokenByAll
	})
}
