package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type StandingThreadsChange struct {
	Opened []PlanThread
	Kept   map[PlanThreadKey]int64
	Left   []int64
	Close  []int64
	Detach []int64
}

func (plan StructurePlan) SettleStandingThreads(known []CrewThreadOrigin) StandingThreadsChange {
	change := StandingThreadsChange{Kept: map[PlanThreadKey]int64{}}
	for _, origin := range known {
		switch {
		case origin.Kind != StructureObjectThread || !origin.IsKept:
		case findPlanThread(plan.Threads, origin.Key).Key == "":
			change.Left = append(change.Left, origin.ThreadID)
			if !origin.IsClosed {
				change.Close = append(change.Close, origin.ThreadID)
			}
		default:
			change.Kept[origin.Key] = origin.ThreadID
		}
	}
	for _, thread := range plan.Threads {
		if _, kept := change.Kept[thread.Key]; !kept {
			change.Opened = append(change.Opened, thread)
		}
	}
	return change
}

func SettleDissolvedThreads(known []CrewThreadOrigin) StandingThreadsChange {
	change := StandingThreadsChange{Kept: map[PlanThreadKey]int64{}}
	for _, origin := range known {
		switch origin.Kind {
		case StructureObjectThread:
			if !origin.IsKept {
				continue
			}
			change.Left = append(change.Left, origin.ThreadID)
			if origin.LinkedAt != nil {
				change.Detach = append(change.Detach, origin.ThreadID)
			} else if !origin.IsClosed {
				change.Close = append(change.Close, origin.ThreadID)
			}
		case StructureObjectTemplate:
			if origin.LinkedAt == nil && !origin.IsClosed {
				change.Close = append(change.Close, origin.ThreadID)
			}
		}
	}
	return change
}

func StandingThreadClosedLine(dissolved bool) string {
	if dissolved {
		return "Thread closed: its crew was dissolved."
	}
	return "Thread closed: the structure of its crew no longer has it."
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

func (plan StructurePlan) ThreadWakeups(key PlanThreadKey) []PlanWakeup {
	return findPlanThread(plan.Threads, key).Wakeups
}

func (plan StructurePlan) ThreadsOfOwner() []PlanThreadKey {
	var keys []PlanThreadKey
	for _, thread := range plan.Threads {
		if thread.HasOwnerPresent() {
			keys = append(keys, thread.Key)
		}
	}
	return keys
}

func (plan StructurePlan) StandingThread(key PlanThreadKey) (PlanThread, bool) {
	thread := findPlanThread(plan.Threads, key)
	return thread, thread.Key != ""
}

func (thread PlanThread) PresentSeats() []SeatKey { return thread.presentSeats() }

func (thread PlanThread) HasOwnerPresent() bool {
	return thread.hasPresent(PlanParticipant{Party: PlanPartyOwner})
}

func (thread PlanThread) OpenFor(crew Crew, ownerUserID int64, now time.Time) Thread {
	return Thread{
		Type: "closed", State: ThreadStateOpen, MandateMode: "floating", TeamVisibility: "team",
		Scope: ThreadScopePersonal, Access: ThreadAccessInvitation, OwnerUserID: &ownerUserID,
		Subject:   TruncateRunes(FillCrewName(thread.Name, crew.Name), apiv3.SubjectMaxLen),
		Goal:      TruncateRunes(FillCrewName(thread.Goal, crew.Name), apiv3.GoalMaxLen),
		CreatedAt: now, LastActivityAt: now,
	}
}
