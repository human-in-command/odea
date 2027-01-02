package domain

import (
	"cmp"
	"slices"
)

type ThreadReader struct {
	Party PlanParty `json:"party"`
	Seat  SeatKey   `json:"seat,omitempty"`
}

func (member CrewMember) reader() ThreadReader {
	return ThreadReader{Party: member.Party, Seat: member.Seat}
}

func areSameReaders(shown, approved []ThreadReader) bool {
	return slices.Equal(sortedReaders(shown), sortedReaders(approved))
}

func sortedReaders(readers []ThreadReader) []ThreadReader {
	sorted := slices.Clone(readers)
	slices.SortFunc(sorted, func(left, right ThreadReader) int {
		return cmp.Or(cmp.Compare(left.Party, right.Party), cmp.Compare(left.Seat, right.Seat))
	})
	return slices.Compact(sorted)
}
