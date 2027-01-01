package domain

type PlanThreadEnd struct {
	Kind  PlanThreadEndKind `json:"kind"`
	Seats []SeatKey         `json:"seats,omitempty"`
}
