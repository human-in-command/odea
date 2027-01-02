package domain

type ThreadLink struct {
	ThreadID          int64
	CrewID            int64
	StructureID       int64
	Version           int
	Key               PlanThreadKey
	IsReservedToOwner bool
	Readers           []ThreadReader
	Replaced          *ReplacedThread
}
