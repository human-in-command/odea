package domain

import (
	"cmp"
	"errors"
	"slices"
)

var (
	ErrOutsideLevels = errors.New("no model within the levels of the seat")
	ErrLevelsUnread  = errors.New("seat levels could not be read")
)

func AskSeatLevels(session RecordedActor) AskedGesture {
	return AskedGesture{Kind: StructureGestureChangeLevel, Targets: []RecordedActor{session}}
}

func (levels SeatLevels) IsBounded() bool { return levels.Lowest != "" || levels.Highest != "" }

func (levels SeatLevels) Admits(level CognitiveLevel) bool {
	if levels.Highest == "" {
		levels.Highest = CognitiveLevelMax
	}
	return isLevelWithin(level, levels)
}

func (levels SeatLevels) Within(level CognitiveLevel) CognitiveLevel {
	if !levels.IsBounded() || !slices.Contains(AllCognitiveLevels(), level) || levels.Admits(level) {
		return level
	}
	order := AllCognitiveLevels()
	if slices.Index(order, level) > slices.Index(order, levels.Lowest) {
		return levels.Highest
	}
	if levels.Lowest == CognitiveLevelMax {
		return level
	}
	return levels.Lowest
}

func (levels SeatLevels) Models(models []AvailableModel) []AvailableModel {
	if !levels.IsBounded() {
		return models
	}
	var kept []AvailableModel
	for _, model := range models {
		for rank, role := range LevelRoles {
			if levels.Admits(CognitiveLevel(role)) && model.ServesRank(rank) {
				kept = append(kept, model)
				break
			}
		}
	}
	return kept
}

func (work CrewWork) LevelBounds(asked AskedGesture, around GestureSurroundings) SeatLevels {
	if work.Mode != CrewBlocks {
		return SeatLevels{}
	}
	if asked.Repeats != 0 {
		return work.relaunchBounds(asked, around)
	}
	if len(asked.Targets) == 0 {
		return SeatLevels{}
	}
	member := around.find(asked.Targets[0]).memberOf(work.CrewID)
	switch {
	case isSeatMember(member):
		seat, _ := work.Situation.Plan.seat(member.Seat)
		return seat.Levels
	case work.Situation.isHelper(member):
		helper := work.Situation.session(member.Lineage)
		return SeatLevels{Highest: firstKnownLevel(helper.Ceiling, helper.Level)}
	}
	return SeatLevels{}
}

func (work CrewWork) relaunchBounds(asked AskedGesture, around GestureSurroundings) SeatLevels {
	if seat, planned := work.Situation.Plan.seat(work.RepeatedSeat); planned {
		return seat.Levels
	}
	launcher := around.find(asked.By).memberOf(work.CrewID)
	if work.Situation.baseSeat(launcher) == "" {
		return SeatLevels{}
	}
	return SeatLevels{Highest: firstKnownLevel(work.Situation.session(launcher.Lineage).Level)}
}

func (levels SeatLevels) RanksNear(rank int) []int {
	var ranks []int
	for candidate, role := range LevelRoles {
		if levels.Admits(CognitiveLevel(role)) && (candidate != MaxRank || rank == MaxRank) {
			ranks = append(ranks, candidate)
		}
	}
	slices.SortFunc(ranks, func(left, right int) int {
		return cmp.Or(cmp.Compare(max(left-rank, rank-left), max(right-rank, rank-right)), cmp.Compare(left, right))
	})
	return ranks
}

func RankOfCognitiveLevel(level CognitiveLevel) int {
	rank, _ := ParseLevel(string(level))
	return rank
}
