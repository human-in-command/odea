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

// ChooseSeatReceiverFor picks the session that receives a write to an open seat. Going
// up from the requested seat, the first seat that admits the writer and has a holder
// receives the write; the least loaded holder of that seat wins. For the owner's agents
// every seat admits them, open or not. For another account only seats open to it do.
// Nothing is found when no admitted seat above has a holder.
func ChooseSeatReceiverFor(plan StructurePlan, open SeatKey, holds []SeatReceiverHold, admits func(key SeatKey) bool) (int64, bool) {
	for key, steps := open, 0; key != "" && steps <= len(plan.Seats); steps++ {
		if admits(key) {
			var candidates []SeatReceiverCandidate
			for _, hold := range holds {
				if hold.Seat == key {
					candidates = append(candidates, hold.Candidate)
				}
			}
			if len(candidates) > 0 {
				return ChooseSeatReceiver(candidates)
			}
		}
		seat, known := plan.seat(key)
		if !known {
			return 0, false
		}
		key = seat.Above
	}
	return 0, false
}
