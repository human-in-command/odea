package domain_test

import (
	"testing"

	"odea/server/internal/domain"
)

func TestSeatTakesTheSessionsOfTheSeatAbove(t *testing.T) {
	desk := domain.Seat{Key: "desk", Above: "lead", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelStandard}}
	top := domain.Seat{Key: "lead", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}}
	for name, tc := range map[string]struct {
		seat     domain.Seat
		launcher domain.SeatKey
		level    domain.CognitiveLevel
		want     bool
	}{
		"the seat above":              {desk, "lead", domain.CognitiveLevelBasic, true},
		"a colleague":                 {desk, "desk", domain.CognitiveLevelBasic, true},
		"a level above the highest":   {desk, "lead", domain.CognitiveLevelMax, true},
		"another seat":                {desk, "billing", domain.CognitiveLevelBasic, false},
		"the seat below":              {top, "desk", domain.CognitiveLevelBasic, false},
		"an unknown level":            {desk, "lead", "", false},
		"a launcher without a seat":   {top, "", domain.CognitiveLevelBasic, false},
		"a seat that is not planned":  {domain.Seat{}, "lead", domain.CognitiveLevelBasic, false},
		"nobody and no seat, at once": {domain.Seat{}, "", domain.CognitiveLevelBasic, false},
	} {
		if got := tc.seat.LaunchedFrom(tc.launcher, tc.level); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestLaunchedLevel(t *testing.T) {
	if got := domain.LaunchedLevel("claude-code", "a-model-nobody-ranks", "", 0, nil, nil); got != "" {
		t.Errorf("an unranked model without a level asked = %q, want unknown", got)
	}
	if got := domain.LaunchedLevel("claude-code", "a-model-nobody-ranks", "", 2, nil, nil); got != domain.CognitiveLevel(domain.LevelRoles[2]) || got == "" {
		t.Errorf("an unranked model with a level asked = %q", got)
	}
}
