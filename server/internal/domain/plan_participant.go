package domain

type PlanParticipant struct {
	Party      PlanParty            `json:"party"`
	Seat       SeatKey              `json:"seat,omitempty"`
	Entry      PlanParticipantEntry `json:"entry"`
	WokenByAll bool                 `json:"woken_by_all"`
}
