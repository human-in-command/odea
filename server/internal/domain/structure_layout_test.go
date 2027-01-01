package domain

import (
	"errors"
	"math"
	"testing"
)

func TestStructureLayoutStaysOnTheSheet(t *testing.T) {
	for _, inside := range []float64{0, -3.5, MaxSheetCoordinate, -MaxSheetCoordinate} {
		for _, position := range []SheetPosition{{X: inside}, {Y: inside}} {
			if err := (StructureLayout{Seats: map[SeatKey]SheetPosition{"desk": position}}).Check(); err != nil {
				t.Errorf("position %v: %v", position, err)
			}
		}
	}
	for _, outside := range []float64{100_000.5, -100_000.5, 1e300, math.Inf(1), math.Inf(-1), math.NaN()} {
		for _, position := range []SheetPosition{{X: outside}, {Y: outside}} {
			for _, layout := range []StructureLayout{
				{Seats: map[SeatKey]SheetPosition{"desk": position}},
				{Threads: map[PlanThreadKey]SheetPosition{"daily": position}},
			} {
				if err := layout.Check(); !errors.Is(err, ErrInvalidInput) {
					t.Errorf("position %v: %v, want invalid input", position, err)
				}
			}
		}
	}
}
