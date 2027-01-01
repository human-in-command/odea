package domain_test

import (
	"errors"
	"testing"

	"odea/server/internal/domain"
)

func TestUnknownLevelNeedsTheOwner(t *testing.T) {
	highest := domain.SeatLevels{Highest: domain.CognitiveLevelExpert}
	lowest := domain.SeatLevels{Lowest: domain.CognitiveLevelBasic}
	atLeast := domain.SeatLevels{Lowest: domain.CognitiveLevelStandard}
	for name, tc := range map[string]struct {
		levels    domain.SeatLevels
		placement domain.SeatPlacement
		want      error
	}{
		"unknown, highest level":       {highest, domain.SeatPlacement{}, domain.ErrSeatLevelUnknown},
		"unknown, lowest level":        {lowest, domain.SeatPlacement{}, domain.ErrSeatLevelUnknown},
		"unknown, placed by the owner": {highest, domain.SeatPlacement{ByOwner: true}, nil},
		"unknown, no limit":            {domain.SeatLevels{}, domain.SeatPlacement{}, nil},
		"known":                        {highest, domain.SeatPlacement{Level: domain.CognitiveLevelBasic}, nil},
		"known, at the highest":        {highest, domain.SeatPlacement{Level: domain.CognitiveLevelExpert}, nil},
		"known, above the highest":     {highest, domain.SeatPlacement{Level: domain.CognitiveLevelMax}, domain.ErrSeatLevelOutside},
		"known, at the lowest":         {atLeast, domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil},
		"known, below the lowest":      {atLeast, domain.SeatPlacement{Level: domain.CognitiveLevelBasic}, domain.ErrSeatLevelOutside},
		"outside, placed by the owner": {highest, domain.SeatPlacement{ByOwner: true, Level: domain.CognitiveLevelMax}, nil},
	} {
		if got := tc.levels.Admit(tc.placement); !errors.Is(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
