package domain

import "slices"

type ThreadApproval struct {
	IsLinked bool
	Readers  []ThreadReader
}

func (approval ThreadApproval) opensPastTo(reader ThreadReader) bool {
	return !approval.IsLinked || slices.Contains(approval.Readers, reader)
}

func (approval ThreadApproval) ReadsFrom(reader ThreadReader, firstNewMessageID int64) int64 {
	if approval.opensPastTo(reader) {
		return 0
	}
	return firstNewMessageID
}

func (plan StructurePlan) ReadersKept(origin CrewThreadOrigin, structureID int64) []ThreadReader {
	if origin.StructureID != structureID {
		return []ThreadReader{}
	}
	return findPlanThread(plan.Threads, origin.Key).pastReaders()
}

func (thread PlanThread) pastReaders() []ThreadReader {
	readers := []ThreadReader{}
	for _, participant := range thread.Participants {
		if participant.Party != PlanPartyOwner {
			readers = append(readers, ThreadReader{Party: participant.Party, Seat: participant.Seat})
		}
	}
	return readers
}
