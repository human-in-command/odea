package apiv3

import "slices"

type AtZero string

const (
	AtZeroStops AtZero = "stops"
	AtZeroBills AtZero = "bills"
)

func AllAtZeros() []AtZero {
	return []AtZero{AtZeroStops, AtZeroBills}
}

func (atZero AtZero) Valid() bool {
	return slices.Contains(AllAtZeros(), atZero)
}
