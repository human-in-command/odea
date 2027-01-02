package domain

type CrewRemovalThread struct {
	ThreadID                int64
	Subject                 string
	PlanObject              CrewRemovalThreadObject
	PlanKey                 string
	OpenRequests            int
	HasExternalParticipants bool
}
