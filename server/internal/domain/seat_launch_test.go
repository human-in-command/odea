package domain_test

import (
	"errors"
	"strings"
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
		refused  error
	}{
		"the seat above":              {desk, "lead", domain.CognitiveLevelBasic, true, nil},
		"a colleague":                 {desk, "desk", domain.CognitiveLevelBasic, true, nil},
		"a level above the highest":   {desk, "lead", domain.CognitiveLevelMax, false, domain.ErrSeatLevelOutside},
		"an unknown level":            {desk, "lead", "", false, domain.ErrSeatLevelUnknown},
		"another seat":                {desk, "billing", domain.CognitiveLevelMax, false, nil},
		"the seat below":              {top, "desk", domain.CognitiveLevelBasic, false, nil},
		"a launcher without a seat":   {top, "", domain.CognitiveLevelBasic, false, nil},
		"a seat that is not planned":  {domain.Seat{}, "lead", domain.CognitiveLevelBasic, false, domain.ErrSeatNotPlanned},
		"nobody and no seat, at once": {domain.Seat{}, "", domain.CognitiveLevelBasic, false, domain.ErrSeatNotPlanned},
	} {
		if got, err := tc.seat.TakesLaunch(tc.launcher, tc.level); got != tc.want || !errors.Is(err, tc.refused) {
			t.Errorf("%s: %v, %v, want %v, %v", name, got, err, tc.want, tc.refused)
		}
	}
}

func TestSeatLaunchRefusalSaysWhatToDo(t *testing.T) {
	desk := domain.SeatLevels{Highest: domain.CognitiveLevelStandard}
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"no such seat":     {domain.ErrSeatNotPlanned, `has no seat "desk"`},
		"a level too high": {desk.Admit(domain.SeatPlacement{Level: domain.CognitiveLevelMax}), "max is above standard"},
		"an unknown level": {desk.Admit(domain.SeatPlacement{}), "is not known"},
	} {
		var refusal *domain.Refusal
		if err := domain.SeatLaunchRefusal("desk", tc.err); !errors.As(err, &refusal) || !strings.Contains(refusal.Why, tc.want) || refusal.WhatToDo == "" {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	if err := domain.SeatLaunchRefusal("desk", nil); err != nil {
		t.Errorf("no error became %v", err)
	}
	if err := domain.SeatLaunchRefusal("desk", domain.ErrConflict); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("another error became %v", err)
	}
}

func TestLaunchedLevel(t *testing.T) {
	if got := domain.LaunchedLevel("claude-code", "a-model-nobody-ranks", "", 0, nil, nil); got != "" {
		t.Errorf("an unranked model without a level asked = %q, want unknown", got)
	}
	if got := domain.LaunchedLevel("claude-code", "a-model-nobody-ranks", "", domain.StandardRank, nil, nil); got != domain.CognitiveLevelStandard {
		t.Errorf("an unranked model with a level asked = %q", got)
	}
}
