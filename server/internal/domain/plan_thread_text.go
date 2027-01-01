package domain

import "odea/shared/apiv3"

type PlanThreadText struct {
	Name *string
	Goal *string
}

func (text PlanThreadText) IsEmpty() bool { return text.Name == nil && text.Goal == nil }

func (plan StructurePlan) TextChangedSince(former StructurePlan, key PlanThreadKey, crewName string) PlanThreadText {
	before, after := findPlanThread(former.Threads, key), findPlanThread(plan.Threads, key)
	var changed PlanThreadText
	if before.Name != after.Name {
		name := TruncateRunes(FillCrewName(after.Name, crewName), apiv3.SubjectMaxLen)
		changed.Name = &name
	}
	if before.Goal != after.Goal {
		goal := TruncateRunes(FillCrewName(after.Goal, crewName), apiv3.GoalMaxLen)
		changed.Goal = &goal
	}
	return changed
}

func (plan StructurePlan) SeatsLeaving(former StructurePlan, key PlanThreadKey) []SeatKey {
	before, after := findPlanThread(former.Threads, key), findPlanThread(plan.Threads, key)
	var leaving []SeatKey
	for _, participant := range before.Participants {
		if participant.Party == PlanPartySeat && !after.hasSeat(participant.Seat) {
			leaving = append(leaving, participant.Seat)
		}
	}
	return leaving
}
