package domain

type AttentionFacts struct {
	Crew         Crew
	Plan         StructurePlan
	Work         CrewWork
	Holds        []SeatHold
	Requests     []AttentionRequest
	LeftRequests []AttentionRequest
	Agreements   []CrewAgreement
	Observations []StructureObservation
	Threads      []AttentionThread
	Handoffs     []AttentionHandoff
}
