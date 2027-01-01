package domain

type StructurePlan struct {
	Seats     []Seat       `json:"seats"`
	Threads   []PlanThread `json:"threads,omitempty"`
	Templates []PlanThread `json:"templates,omitempty"`
}
