package domain

type PlanThread struct {
	Key          PlanThreadKey     `json:"key"`
	Name         string            `json:"name"`
	Goal         string            `json:"goal,omitempty"`
	Participants []PlanParticipant `json:"participants"`
	Wakeups      []PlanWakeup      `json:"wakeups,omitempty"`
	Documents    []PlanDocumentKey `json:"documents,omitempty"`
	End          PlanThreadEnd     `json:"end"`
}
