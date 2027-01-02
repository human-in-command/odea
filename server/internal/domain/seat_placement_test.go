package domain_test

import (
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func placementWork(mode domain.CrewMode) domain.CrewWork {
	underTop, underLeft := 4, 2
	return domain.CrewWork{
		CrewID: 10,
		Mode:   mode,
		Situation: domain.CrewSituation{
			Owner: 7,
			Plan: domain.StructurePlan{
				Seats: []domain.Seat{
					{
						Key: "top", Name: "Top", HeldBy: domain.PlanCount{AtMost: 1}, SessionsUnder: &underTop,
						Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert},
					},
					{
						Key: "left", Name: "Left", Above: "top", HeldBy: domain.PlanCount{AtMost: 2}, SessionsUnder: &underLeft,
						Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelExpert},
					},
					{
						Key: "low", Name: "Low", Above: "left", HeldBy: domain.PlanCount{AtMost: 2},
						Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelBasic, Highest: domain.CognitiveLevelAdvanced},
					},
				},
			},
			Sessions: []domain.CrewSession{
				{Lineage: 1, Seat: "top", Level: domain.CognitiveLevelExpert, CanAnswer: true},
				{Lineage: 2, Seat: "left", Level: domain.CognitiveLevelAdvanced, CanAnswer: true},
				{Lineage: 3, Seat: "low", Level: domain.CognitiveLevelStandard, CanAnswer: true},
			},
		},
	}
}

func TestHasFreePlaceCountsHeldByAndSessionsUnder(t *testing.T) {
	under := func(n int) *int { return &n }
	cases := []struct {
		name      string
		change    func(*domain.CrewSituation)
		seat      domain.SeatKey
		countsFor domain.SeatKey
		want      bool
	}{
		{"room in seat and above", nil, "low", "", true},
		{"seat not in plan", nil, "gone", "", false},
		{"unplanned under unknown seat", nil, "", "gone", false},
		{"both empty", nil, "", "", false},
		{"seat full", nil, "top", "", false},
		{"seat lowered below existing", func(s *domain.CrewSituation) {
			s.Sessions = append(s.Sessions, domain.CrewSession{Lineage: 4, Seat: "low"})
			s.Plan.Seats[2].HeldBy = domain.PlanCount{AtMost: 1}
		}, "low", "", false},
		{"direct seat above at sessions_under", func(s *domain.CrewSituation) {
			s.Sessions = append(s.Sessions, domain.CrewSession{Lineage: 4, Under: "left"})
		}, "low", "", false},
		{"direct seat above lowered below existing", func(s *domain.CrewSituation) {
			s.Sessions = append(s.Sessions, domain.CrewSession{Lineage: 4, Under: "left"})
			s.Plan.Seats[1].SessionsUnder = under(1)
		}, "low", "", false},
		{"top seat above at sessions_under", func(s *domain.CrewSituation) {
			s.Sessions = append(s.Sessions,
				domain.CrewSession{Lineage: 4, Under: "top"},
				domain.CrewSession{Lineage: 5, Under: "top"},
			)
		}, "low", "", false},
		{"seat above forbids any session under", func(s *domain.CrewSituation) {
			s.Plan.Seats[1].SessionsUnder = under(0)
		}, "low", "", false},
		{"unplanned helper with room under seat and above", nil, "", "left", true},
		{"unplanned helper when its seat is at sessions_under", func(s *domain.CrewSituation) {
			s.Sessions = append(s.Sessions, domain.CrewSession{Lineage: 4, Under: "left"})
		}, "", "left", false},
		{"unplanned helper when an ancestor is at sessions_under", func(s *domain.CrewSituation) {
			s.Sessions = append(s.Sessions,
				domain.CrewSession{Lineage: 4, Under: "top"},
				domain.CrewSession{Lineage: 5, Under: "top"},
			)
		}, "", "left", false},
		{"unplanned helper when its seat has sessions_under zero", func(s *domain.CrewSituation) {
			s.Plan.Seats[2].SessionsUnder = under(0)
		}, "", "low", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			situation := placementWork(domain.CrewObserves).Situation
			if tc.change != nil {
				tc.change(&situation)
			}
			if got := situation.HasFreePlace(tc.seat, tc.countsFor); got != tc.want {
				t.Errorf("HasFreePlace(%q, %q) = %t, want %t", tc.seat, tc.countsFor, got, tc.want)
			}
		})
	}
}

func TestJudgePlacementFollowsTheRuleInBlockMode(t *testing.T) {
	cases := []struct {
		name      string
		mode      domain.CrewMode
		change    func(*domain.CrewWork)
		seat      domain.SeatKey
		placement domain.SeatPlacement
		wantErr   error
		wantCode  apiv3.RefusalCode
		wantWhy   string
	}{
		{"observe allows unknown level", domain.CrewObserves, nil, "left", domain.SeatPlacement{}, nil, "", ""},
		{"observe allows over limit", domain.CrewObserves, nil, "top", domain.SeatPlacement{Level: domain.CognitiveLevelMax}, nil, "", ""},
		{"observe refuses unknown seat", domain.CrewObserves, nil, "gone", domain.SeatPlacement{ByOwner: true}, domain.ErrSeatNotPlanned, "", ""},
		{"block refuses unknown seat even for owner", domain.CrewBlocks, nil, "gone", domain.SeatPlacement{ByOwner: true}, domain.ErrSeatNotPlanned, "", ""},
		{"block allows valid placement", domain.CrewBlocks, nil, "left", domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil, "", ""},
		{"block allows owner with unknown level and full seat", domain.CrewBlocks, nil, "top", domain.SeatPlacement{ByOwner: true}, nil, "", ""},
		{"block refuses unknown level with 409", domain.CrewBlocks, nil, "left", domain.SeatPlacement{}, nil, apiv3.CodeStructureRefuses, "unknown level"},
		{"block refuses level below lowest with 409", domain.CrewBlocks, nil, "left", domain.SeatPlacement{Level: domain.CognitiveLevelBasic}, nil, apiv3.CodeStructureRefuses, `between "standard" and "expert"`},
		{"block refuses level above highest with 409", domain.CrewBlocks, nil, "low", domain.SeatPlacement{Level: domain.CognitiveLevelMax}, nil, apiv3.CodeStructureRefuses, `between "basic" and "advanced"`},
		{"block refuses full held_by with 409", domain.CrewBlocks, nil, "top", domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil, apiv3.CodeStructureRefuses, "held by 1 of 1"},
		{"block refuses full sessions_under above with 409", domain.CrewBlocks, func(work *domain.CrewWork) {
			work.Situation.Sessions = append(work.Situation.Sessions, domain.CrewSession{Lineage: 4, Under: "left"})
		}, "low", domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil, apiv3.CodeStructureRefuses, "2 sessions under"},
		{"block refuses manual pause for non-owner with 409", domain.CrewBlocks, func(work *domain.CrewWork) {
			work.Situation.PausedManually = true
		}, "left", domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil, apiv3.CodeStructureRefuses, "paused"},
		{"block allows owner placement during manual pause", domain.CrewBlocks, func(work *domain.CrewWork) {
			work.Situation.PausedManually = true
		}, "left", domain.SeatPlacement{ByOwner: true, Level: domain.CognitiveLevelStandard}, nil, "", ""},
		{"block refuses non-missing seat during auto pause with 409", domain.CrewBlocks, func(work *domain.CrewWork) {
			work.Situation.Absences = []domain.CrewAbsence{{Seat: "left"}}
		}, "low", domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil, apiv3.CodeStructureRefuses, "paused"},
		{"block allows missing seat during auto pause", domain.CrewBlocks, func(work *domain.CrewWork) {
			work.Situation.Absences = []domain.CrewAbsence{{Seat: "left"}}
		}, "left", domain.SeatPlacement{Level: domain.CognitiveLevelStandard}, nil, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := placementWork(tc.mode)
			if tc.change != nil {
				tc.change(&work)
			}
			err := work.JudgePlacement(tc.seat, tc.placement)
			switch {
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
			case tc.wantCode != "":
				var refusal *domain.Refusal
				if !errors.As(err, &refusal) || refusal.Code != tc.wantCode || refusal.HTTPStatus() != 409 || refusal.WhatToDo == "" || !strings.Contains(refusal.Why, tc.wantWhy) {
					t.Fatalf("err = %v, want 409 %s mentioning %q with what_to_do", err, tc.wantCode, tc.wantWhy)
				}
			case err != nil:
				t.Fatalf("unexpected err: %v", err)
			}
		})
	}
}

func TestAdmitsReturnChecksRoomAndBlockRule(t *testing.T) {
	cases := []struct {
		name      string
		mode      domain.CrewMode
		change    func(*domain.CrewWork)
		seat      domain.SeatKey
		countsFor domain.SeatKey
		level     domain.CognitiveLevel
		ceiling   domain.CognitiveLevel
		want      bool
	}{
		{"observe admits unknown level when free", domain.CrewObserves, nil, "left", "", "", "", true},
		{"observe refuses when sessions_under full", domain.CrewObserves, func(w *domain.CrewWork) {
			w.Situation.Sessions = append(w.Situation.Sessions, domain.CrewSession{Lineage: 4, Under: "left"})
		}, "low", "", domain.CognitiveLevelStandard, "", false},
		{"block admits in-range level when free", domain.CrewBlocks, nil, "left", "", domain.CognitiveLevelStandard, "", true},
		{"block refuses unknown level", domain.CrewBlocks, nil, "left", "", "", "", false},
		{"block refuses below lowest", domain.CrewBlocks, nil, "left", "", domain.CognitiveLevelBasic, "", false},
		{"block refuses above highest", domain.CrewBlocks, nil, "low", "", domain.CognitiveLevelExpert, "", false},
		{"block admits unplanned helper within ceiling", domain.CrewBlocks, nil, "", "left", domain.CognitiveLevelStandard, domain.CognitiveLevelAdvanced, true},
		{"block refuses unplanned helper above ceiling", domain.CrewBlocks, nil, "", "left", domain.CognitiveLevelExpert, domain.CognitiveLevelAdvanced, false},
		{"block refuses unplanned helper with unknown level", domain.CrewBlocks, nil, "", "left", "", domain.CognitiveLevelAdvanced, false},
		{"block admits returning seat during manual pause", domain.CrewBlocks, func(w *domain.CrewWork) {
			w.Situation.PausedManually = true
		}, "left", "", domain.CognitiveLevelStandard, "", true},
		{"block admits returning non-missing seat during auto pause", domain.CrewBlocks, func(w *domain.CrewWork) {
			w.Situation.Absences = []domain.CrewAbsence{{Seat: "left"}}
		}, "low", "", domain.CognitiveLevelStandard, "", true},
		{"block still refuses returning seat with wrong level during manual pause", domain.CrewBlocks, func(w *domain.CrewWork) {
			w.Situation.PausedManually = true
		}, "left", "", domain.CognitiveLevelBasic, "", false},
		{"block still refuses returning seat when full during manual pause", domain.CrewBlocks, func(w *domain.CrewWork) {
			w.Situation.PausedManually = true
		}, "top", "", domain.CognitiveLevelExpert, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := placementWork(tc.mode)
			if tc.change != nil {
				tc.change(&work)
			}
			if got := work.AdmitsReturn(tc.seat, tc.countsFor, tc.level, tc.ceiling); got != tc.want {
				t.Errorf("AdmitsReturn(%q, %q, %q, %q) = %t, want %t", tc.seat, tc.countsFor, tc.level, tc.ceiling, got, tc.want)
			}
		})
	}
}
