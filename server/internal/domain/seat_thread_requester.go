package domain

type SeatThreadRequester string

const (
	SeatThreadForOwnerAgents SeatThreadRequester = "owner_agents"
	SeatThreadForOutside     SeatThreadRequester = "outside"
)

func AllSeatThreadRequesters() []SeatThreadRequester {
	return []SeatThreadRequester{SeatThreadForOwnerAgents, SeatThreadForOutside}
}

func (value SeatThreadRequester) Valid() bool { return inList(value, AllSeatThreadRequesters()) }
