package domain

import (
	"cmp"
	"slices"
	"time"
)

type SeatReceiverCandidate struct {
	Lineage      int64
	OpenRequests int
	StartedAt    time.Time
}

func ChooseSeatReceiver(candidates []SeatReceiverCandidate) (int64, bool) {
	if len(candidates) == 0 {
		return 0, false
	}
	ranked := slices.Clone(candidates)
	slices.SortFunc(ranked, func(left, right SeatReceiverCandidate) int {
		return cmp.Or(
			cmp.Compare(left.OpenRequests, right.OpenRequests),
			left.StartedAt.Compare(right.StartedAt),
			cmp.Compare(left.Lineage, right.Lineage),
		)
	})
	return ranked[0].Lineage, true
}

// SeatReceiverHold is one session holding a seat of a crew, with what ChooseSeatReceiver counts.
type SeatReceiverHold struct {
	Seat      SeatKey
	Candidate SeatReceiverCandidate
}

// ChooseSeatReceiverFor picks the session that receives a write to an open seat. The
// write goes up only while a seat has no holder at all. At the first seat that has one,
// only the holders the writer can already reach compete; with none reachable, there is
// no receiver and the write goes nowhere.
func ChooseSeatReceiverFor(plan StructurePlan, open SeatKey, holds []SeatReceiverHold, reachable func(lineage int64) bool) (int64, bool) {
	for key, steps := open, 0; key != "" && steps <= len(plan.Seats); steps++ {
		var candidates []SeatReceiverCandidate
		held := false
		for _, hold := range holds {
			if hold.Seat != key {
				continue
			}
			held = true
			if reachable(hold.Candidate.Lineage) {
				candidates = append(candidates, hold.Candidate)
			}
		}
		if held {
			return ChooseSeatReceiver(candidates)
		}
		seat, known := plan.seat(key)
		if !known {
			return 0, false
		}
		key = seat.Above
	}
	return 0, false
}
