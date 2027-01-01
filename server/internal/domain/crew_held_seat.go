package domain

type CrewHeldSeat struct {
	Key      SeatKey `json:"key"`
	Name     string  `json:"name"`
	Sessions int     `json:"sessions"`
}
