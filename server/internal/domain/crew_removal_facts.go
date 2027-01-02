package domain

type CrewRemovalFacts struct {
	ActiveCrewCount   int
	WaitingRemoval    bool
	Sessions          []CrewRemovalSessionFact
	Threads           []CrewRemovalThreadFact
	PendingAgreements int
	OpenRequests      int
	ScheduledWakeups  int
}
