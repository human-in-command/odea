package domain

type PlanWakeup struct {
	After PlanDuration  `json:"after,omitempty"`
	Every PlanDuration  `json:"every,omitempty"`
	Days  []PlanWeekday `json:"days,omitempty"`
	At    string        `json:"at,omitempty"`
	Seats []SeatKey     `json:"seats"`
	Text  string        `json:"text"`
}
