package domain

import (
	"maps"
	"slices"
)

type PlanWakeRule struct {
	Sessions []int64
	Quiet    []int64
}

func (thread PlanThread) leavesAsleep(member CrewMember) bool {
	return slices.ContainsFunc(thread.Participants, func(participant PlanParticipant) bool {
		return participant.Party == member.Party && participant.Seat == member.Seat && !participant.WokenByAll
	})
}

func (thread PlanThread) WakeRuleOf(seated map[SeatKey][]int64) PlanWakeRule {
	var rule PlanWakeRule
	for _, seat := range slices.Sorted(maps.Keys(seated)) {
		rule.Sessions = append(rule.Sessions, seated[seat]...)
		if thread.leavesAsleep(CrewMember{Party: PlanPartySeat, Seat: seat}) {
			rule.Quiet = append(rule.Quiet, seated[seat]...)
		}
	}
	return rule
}

func (plan StructurePlan) ThreadsQuietToSeat(seat SeatKey) []PlanThreadKey {
	var keys []PlanThreadKey
	for _, thread := range plan.Threads {
		if thread.leavesAsleep(CrewMember{Party: PlanPartySeat, Seat: seat}) {
			keys = append(keys, thread.Key)
		}
	}
	return keys
}
