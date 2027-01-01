package domain

type SeatThreadOpening struct {
	Total       PlanCount                   `json:"total"`
	PerTemplate map[PlanThreadKey]PlanCount `json:"per_template,omitempty"`
	OnRequestOf []SeatThreadRequester       `json:"on_request_of,omitempty"`
}
