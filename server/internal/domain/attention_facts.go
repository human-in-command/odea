package domain

type AttentionFacts struct {
	Crew         Crew
	Plan         StructurePlan
	Holds        []SeatHold
	Requests     []AttentionRequest
	Agreements   []CrewAgreement
	Observations []StructureObservation
	Threads      []AttentionThread
}
