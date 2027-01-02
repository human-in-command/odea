package domain

type CrewHeldSeats struct {
	CrewID   int64          `json:"crew_id"`
	CrewName string         `json:"crew_name"`
	Seats    []CrewHeldSeat `json:"seats"`
}
