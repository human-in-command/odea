package domain

type SeatLevels struct {
	Lowest  CognitiveLevel `json:"lowest,omitempty"`
	Highest CognitiveLevel `json:"highest"`
}
