package domain

type StructureLayout struct {
	Seats   map[SeatKey]SheetPosition       `json:"seats,omitempty"`
	Threads map[PlanThreadKey]SheetPosition `json:"threads,omitempty"`
}
