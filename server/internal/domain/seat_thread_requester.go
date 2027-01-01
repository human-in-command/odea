package domain

type SeatThreadRequester string

const (
	SeatThreadForOwnerAgents SeatThreadRequester = "owner_agents"
	SeatThreadForOutside     SeatThreadRequester = "outside"
)

func AllSeatThreadRequesters() []SeatThreadRequester {
	return []SeatThreadRequester{SeatThreadForOwnerAgents, SeatThreadForOutside}
}

func (value SeatThreadRequester) party() PlanParty {
	if value == SeatThreadForOutside {
		return PlanPartyOutside
	}
	return PlanPartyOwnerAgents
}

func (value SeatThreadRequester) Valid() bool { return inList(value, AllSeatThreadRequesters()) }
