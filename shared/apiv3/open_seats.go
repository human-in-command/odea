package apiv3

type OpenSeatEntry struct {
	Address          string `json:"address"`
	Seat             string `json:"seat"`
	SeatName         string `json:"seat_name"`
	CrewName         string `json:"crew_name"`
	StructurePurpose string `json:"structure_purpose,omitempty"`
}
