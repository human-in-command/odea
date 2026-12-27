package domain

import "strings"

// LevelWinners keeps at each level one model per subscription and quota scope (#2734);
// call it on what is left after the filters, so that the next grid line can take over.
func (a Arbiter) LevelWinners(models []AvailableModel) []AvailableModel {
	out := append([]AvailableModel(nil), models...)
	for _, level := range AllLevelRanks {
		winners := a.winnersOfLevel(models, level)
		for i, m := range models {
			if !servesLevel(m, level) || sameLevelModel(m, winners[a.levelSlot(m)]) {
				continue
			}
			served := out[i].LevelsServed
			if !served.Computed() {
				served = LevelsServedOf(m.Rank, m.UpToRank)
				served.MarkComputed()
			}
			served.ClearLevel(level)
			out[i].LevelsServed = served
		}
	}
	return out
}

func (a Arbiter) winnersOfLevel(models []AvailableModel, level int) map[string]AvailableModel {
	winners := make(map[string]AvailableModel)
	for _, m := range models {
		if !servesLevel(m, level) {
			continue
		}
		slot := a.levelSlot(m)
		winner, taken := winners[slot]
		if taken {
			if !takesSlot(m, winner, level) {
				continue
			}
		}
		winners[slot] = m
	}
	return winners
}

// takesSlot puts the owner's choice before any default, whatever its tool.
func takesSlot(model, winner AvailableModel, level int) bool {
	if chosen := model.ChosenLevels.Has(level); chosen != winner.ChosenLevels.Has(level) {
		return chosen
	}
	if notch := isNotchOf(model, level); notch != isNotchOf(winner, level) {
		return !notch
	}
	return IsNativeProvider(model.Tool, model.Account) && !IsNativeProvider(winner.Tool, winner.Account)
}

func (a Arbiter) levelSlot(m AvailableModel) string {
	return m.DecisionKey() + "|" + strings.Join(a.scopesOf(m), ",")
}

func servesLevel(m AvailableModel, level int) bool {
	if m.LevelsServed.Computed() {
		return m.LevelsServed.Has(level)
	}
	return LevelsServedOf(m.Rank, m.UpToRank).Has(level)
}

func sameLevelModel(x, y AvailableModel) bool {
	return x.Effort == y.Effort && modelKey(x.ID) == modelKey(y.ID)
}
