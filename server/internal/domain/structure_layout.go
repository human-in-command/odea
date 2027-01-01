package domain

import (
	"fmt"
	"maps"
	"slices"
)

type StructureLayout struct {
	Seats   map[SeatKey]SheetPosition       `json:"seats,omitempty"`
	Threads map[PlanThreadKey]SheetPosition `json:"threads,omitempty"`
}

func (layout StructureLayout) Check() error {
	if refusal := checkPositions("seat", layout.Seats, StructureSeatsMax); refusal != nil {
		return refusal
	}
	if refusal := checkPositions("thread", layout.Threads, StructureThreadsMax); refusal != nil {
		return refusal
	}
	return nil
}

func (layout StructureLayout) Within(plan StructurePlan) StructureLayout {
	kept := StructureLayout{Seats: map[SeatKey]SheetPosition{}, Threads: map[PlanThreadKey]SheetPosition{}}
	for _, seat := range plan.Seats {
		if position, placed := layout.Seats[seat.Key]; placed {
			kept.Seats[seat.Key] = position
		}
	}
	for _, thread := range slices.Concat(plan.Threads, plan.Templates) {
		if position, placed := layout.Threads[thread.Key]; placed {
			kept.Threads[thread.Key] = position
		}
	}
	return kept
}

func checkPositions[Key SeatKey | PlanThreadKey](resource string, positions map[Key]SheetPosition, most int) *Refusal {
	if len(positions) > most {
		return boundRefusal("structure", "", "positions", "positions", len(positions), most)
	}
	for _, key := range slices.Sorted(maps.Keys(positions)) {
		if !isPlanKey(string(key)) {
			return planRefusal(PlanProblemPositionKey, resource, string(key), "layout", fmt.Sprintf("A position is given for %q, which is not a key.", key), planKeyAdvice)
		}
		if !positions[key].Valid() {
			return planRefusal(PlanProblemPositionOutside, resource, string(key), "layout", fmt.Sprintf("The position of %s %q is outside the sheet.", resource, key),
				fmt.Sprintf("Keep both coordinates between -%d and %d.", MaxSheetCoordinate, MaxSheetCoordinate))
		}
	}
	return nil
}
