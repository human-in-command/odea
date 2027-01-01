package domain

import "slices"

type crewLoss struct {
	Seat        SeatKey
	IsStopped   bool
	Thread      PlanThreadKey
	Participant PlanParticipant
}

func (move CrewMove) lossesOf(key SeatKey) []crewLoss {
	before, after := move.Before.Structure.Plan, move.After.Structure.Plan
	var losses []crewLoss
	if _, kept := after.seat(key); !kept {
		losses = append(losses, crewLoss{Seat: key})
		if !move.IsRemoval {
			losses = append(losses, crewLoss{Seat: key, IsStopped: true})
		}
	}
	for _, thread := range before.Threads {
		if !thread.hasSeat(key) {
			continue
		}
		next := findPlanThread(after.Threads, thread.Key)
		if next.Key == "" {
			losses = append(losses, crewLoss{Thread: thread.Key})
			continue
		}
		for _, participant := range thread.Participants {
			if !slices.ContainsFunc(next.Participants, participant.isSameParty) {
				losses = append(losses, crewLoss{Thread: thread.Key, Participant: PlanParticipant{Party: participant.Party, Seat: participant.Seat}})
			}
		}
	}
	return losses
}

func (move CrewMove) takesNoMoreThan(former CrewMove, key SeatKey) bool {
	before := former.lossesOf(key)
	return !slices.ContainsFunc(move.lossesOf(key), func(loss crewLoss) bool {
		return !slices.Contains(before, loss) && !slices.Contains(before, crewLoss{Thread: loss.Thread})
	})
}

func (move CrewMove) takesSameAs(former CrewMove, key SeatKey) bool {
	now, before := move.lossesOf(key), former.lossesOf(key)
	return len(now) == len(before) && !slices.ContainsFunc(now, func(loss crewLoss) bool { return !slices.Contains(before, loss) })
}
