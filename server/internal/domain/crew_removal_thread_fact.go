package domain

type CrewRemovalThreadFact struct {
	ThreadID                int64
	Subject                 string
	PlanObject              CrewRemovalThreadObject
	PlanKey                 string
	IsLinked                bool
	IsOpen                  bool
	OpenRequests            int
	HasExternalParticipants bool
}
