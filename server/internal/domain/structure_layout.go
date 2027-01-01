package domain

import "fmt"

type StructureLayout struct {
	Seats   map[SeatKey]SheetPosition       `json:"seats,omitempty"`
	Threads map[PlanThreadKey]SheetPosition `json:"threads,omitempty"`
}

func (layout StructureLayout) Check() error {
	for key, position := range layout.Seats {
		if !position.Valid() {
			return fmt.Errorf("the position of seat %q is outside the sheet: %w", key, ErrInvalidInput)
		}
	}
	for key, position := range layout.Threads {
		if !position.Valid() {
			return fmt.Errorf("the position of thread %q is outside the sheet: %w", key, ErrInvalidInput)
		}
	}
	return nil
}
