package domain

type ThreadLinkReader struct {
	ThreadReader
	SeatName string
	Entry    PlanParticipantEntry
	Sessions []string
}
