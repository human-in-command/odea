package domain

import "fmt"

type CrewMember struct {
	Party   PlanParty
	Seat    SeatKey
	Account int64
	Lineage int64
	Guest   int64
}

func (member CrewMember) isSame(other CrewMember) bool {
	if member.Party != other.Party {
		return false
	}
	switch member.Party {
	case PlanPartyOwner:
		return true
	case PlanPartySeat, PlanPartyOwnerAgents:
		return member.Seat == other.Seat && member.Lineage != 0 && member.Lineage == other.Lineage
	case PlanPartyOutside:
		return member.Guest == other.Guest && member.Account == other.Account && member.Lineage == other.Lineage &&
			(member.Guest != 0 || member.Account != 0 || member.Lineage != 0)
	}
	return false
}

func (member CrewMember) describe() string {
	switch member.Party {
	case PlanPartySeat:
		return fmt.Sprintf("seat %q", member.Seat)
	case PlanPartyOwner:
		return "the owner"
	case PlanPartyOutside:
		return "someone from outside"
	case PlanPartyOwnerAgents:
		return "an agent of the owner without a seat"
	}
	return "everyone in this thread"
}
