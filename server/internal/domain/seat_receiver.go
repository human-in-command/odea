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
