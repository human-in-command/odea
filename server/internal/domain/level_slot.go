package domain

import "strings"

type LevelSlotSource string

const (
	LevelSlotDefault LevelSlotSource = "default"
	LevelSlotChoice  LevelSlotSource = "choice"
	LevelSlotNone    LevelSlotSource = "none"
)

func AllLevelSlotSources() []LevelSlotSource {
	return []LevelSlotSource{LevelSlotDefault, LevelSlotChoice, LevelSlotNone}
}

func LevelSlotSourceOf(choices []LevelModelChoice, model AvailableModel, rank int) LevelSlotSource {
	chosen, _ := chosenAtLevel(choices, model, rank)
	if chosen != "" && (strings.EqualFold(chosen, model.LevelID()) || BareModelID(chosen) == BareModelID(model.LevelID())) {
		return LevelSlotChoice
	}
	return LevelSlotDefault
}

// LevelEmptiedByChoice reports whether the owner chose no model for the level of this one.
func LevelEmptiedByChoice(choices []LevelModelChoice, model AvailableModel, rank int) bool {
	chosen, ok := chosenAtLevel(choices, model, rank)
	return ok && chosen == ""
}

func chosenAtLevel(choices []LevelModelChoice, model AvailableModel, rank int) (string, bool) {
	exact, wild := levelChoicesFor(choicesForModel(choices, model), model.Tool, model.Account)
	if chosen, ok := exact[rank]; ok {
		return chosen, true
	}
	chosen, ok := wild[rank]
	return chosen, ok
}
