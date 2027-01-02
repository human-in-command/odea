package domain

type ThreadLinkParticipant struct {
	ID         int64
	Handle     string
	Party      PlanParty
	IsForeseen bool
}
