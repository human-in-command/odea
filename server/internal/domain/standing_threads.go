package domain

import "slices"

type StandingThreadsChange struct {
	Opened []PlanThread
	Left   []int64
}

func (plan StructurePlan) SettleStandingThreads(known []CrewThreadOrigin) StandingThreadsChange {
	var change StandingThreadsChange
	kept := map[PlanThreadKey]bool{}
	for _, origin := range known {
		switch {
		case origin.Kind != StructureObjectThread || !origin.IsKept:
		case findPlanThread(plan.Threads, origin.Key).Key == "":
			change.Left = append(change.Left, origin.ThreadID)
		default:
			kept[origin.Key] = true
		}
	}
	for _, thread := range plan.Threads {
		if !kept[thread.Key] {
			change.Opened = append(change.Opened, thread)
		}
	}
	return change
}

func (plan StructurePlan) EndOfThread(kind StructureObject, key PlanThreadKey) PlanThreadEnd {
	if kind == StructureObjectThread {
		return PlanThreadEnd{Kind: PlanThreadEndsNever}
	}
	return findPlanThread(plan.Templates, key).End
}

func (plan StructurePlan) ThreadsPresentToSeat(seat SeatKey) []PlanThreadKey {
	var keys []PlanThreadKey
	for _, thread := range plan.Threads {
		if slices.Contains(thread.presentSeats(), seat) {
			keys = append(keys, thread.Key)
		}
	}
	return keys
}

func (thread PlanThread) PresentSeats() []SeatKey { return thread.presentSeats() }

func (thread PlanThread) HasOwnerPresent() bool {
	return thread.hasPresent(PlanParticipant{Party: PlanPartyOwner})
}
