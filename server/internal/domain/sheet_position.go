package domain

import "math"

const MaxSheetCoordinate = 100_000

type SheetPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (position SheetPosition) Valid() bool {
	return math.Abs(position.X) <= MaxSheetCoordinate && math.Abs(position.Y) <= MaxSheetCoordinate
}
