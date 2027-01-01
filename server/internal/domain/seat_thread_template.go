package domain

type SeatThreadTemplate struct {
	Template PlanThreadKey `json:"template"`
	AtMost   *int          `json:"at_most,omitempty"`
}
