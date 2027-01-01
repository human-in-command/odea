package domain

type SeatThreadOpening struct {
	Total       *PlanCount            `json:"total"`
	Templates   []SeatThreadTemplate  `json:"templates,omitempty"`
	OnRequestOf []SeatThreadRequester `json:"on_request_of,omitempty"`
}
