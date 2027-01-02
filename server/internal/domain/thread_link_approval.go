package domain

type ThreadLinkApproval struct {
	ThreadID        int64
	StructureID     int64
	Version         int
	Readers         []ThreadReader
	Participants    []int64
	LostInvitations int
}
