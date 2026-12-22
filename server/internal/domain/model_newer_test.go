package domain

import (
	"slices"
	"testing"
)

func newerInstallation(machine int64, tool string, models ...string) Installation {
	list := ""
	for i, id := range models {
		if i > 0 {
			list += ","
		}
		list += `"` + id + `"`
	}
	return Installation{ID: machine, MachineID: machine, Tool: tool, Capabilities: []byte(`{"models":[` + list + `]}`)}
}

// servingModels is what a launch reads: the models of the installations under the choices.
func servingModels(insts []Installation, choices ...LevelModelChoice) []AvailableModel {
	return ApplyLevelChoices(ModelsFor(insts), choices, nil)
}

func opusChoice(modelID string) LevelModelChoice {
	return LevelModelChoice{Tool: "claude-code", Provider: "anthropic", LevelRank: ExpertRank, ModelID: modelID}
}

func TestNewerModels(t *testing.T) {
	for name, c := range map[string]struct {
		declared []string
		choices  []LevelModelChoice
		want     []string
	}{
		"newer version":            {declared: []string{"claude-opus-5-6", "claude-opus-5-7"}, want: []string{"claude-opus-5-7"}},
		"newest of two":            {declared: []string{"claude-opus-5-6", "claude-opus-5-7", "claude-opus-6"}, want: []string{"claude-opus-6"}},
		"older only":               {declared: []string{"claude-opus-5-6", "claude-opus-5-5"}},
		"same version":             {declared: []string{"claude-opus-5-6", "claude-opus-5.6"}},
		"another family":           {declared: []string{"claude-opus-5-6", "claude-mythos-7"}},
		"max level":                {declared: []string{"claude-fable-5-2", "claude-fable-6"}},
		"level emptied":            {declared: []string{"claude-opus-5-6", "claude-opus-5-7"}, choices: []LevelModelChoice{opusChoice("")}},
		"level given to another":   {declared: []string{"claude-opus-5-6", "claude-opus-5-7"}, choices: []LevelModelChoice{opusChoice("claude-sonnet-5-6")}},
		"owner chose the newer":    {declared: []string{"claude-opus-5-6", "claude-opus-5-7"}, choices: []LevelModelChoice{opusChoice("claude-opus-5-7")}},
		"owner chose an older one": {declared: []string{"claude-opus-5-6", "claude-opus-5-7", "claude-opus-5-8"}, choices: []LevelModelChoice{opusChoice("claude-opus-5-7")}, want: []string{"claude-opus-5-8"}},
	} {
		insts := []Installation{newerInstallation(1, "claude-code", c.declared...)}
		var got []string
		for _, o := range NewerModels(servingModels(insts, c.choices...), insts, nil, nil) {
			got = append(got, o.Model)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: offers %v, want %v", name, got, c.want)
		}
	}
}

func TestNewerModelsCountMachinesAndNeverGuessAPrice(t *testing.T) {
	insts := []Installation{
		newerInstallation(1, "claude-code", "claude-opus-5-6", "claude-opus-5-7"),
		newerInstallation(2, "claude-code", "claude-opus-5-6"),
	}
	offers := NewerModels(servingModels(insts), insts, nil, nil)
	if len(offers) != 1 {
		t.Fatalf("offers = %+v", offers)
	}
	if o := offers[0]; o.Machines != 1 || o.MachinesTotal != 2 || o.Price != nil || o.Rank != ExpertRank {
		t.Errorf("offer = %+v, want expert, 1 machine out of 2, price unknown", o)
	}
	hidden := []HiddenNewerModel{{Tool: "claude-code", Provider: "anthropic", Rank: ExpertRank, Model: "claude-opus-5-7"}}
	if left := NewerModels(servingModels(insts), insts, nil, hidden); len(left) != 0 {
		t.Errorf("hidden offer still there: %+v", left)
	}
}

// A choice naming a model the grid lists no line for yet starts it like its {version}
// line: the effort and, for a model listed at two efforts, the settings.
func TestChoiceOfAnUnlistedVersionTakesTheEffortOfItsLine(t *testing.T) {
	for name, c := range map[string]struct {
		rank               int
		choice, id, effort string
	}{
		"one effort":    {rank: ExpertRank, choice: "claude-opus-9", id: "claude-opus-9", effort: "high"},
		"second effort": {rank: StandardRank, choice: "claude-haiku-9-high", id: "claude-haiku-9", effort: "high"},
		"first effort":  {rank: BasicRank, choice: "claude-haiku-9", id: "claude-haiku-9", effort: "low"},
		"other level":   {rank: AdvancedRank, choice: "claude-opus-9", id: "claude-opus-9"},
		"no family":     {rank: ExpertRank, choice: "claude-mythos-9", id: "claude-mythos-9"},
	} {
		out := ApplyLevelChoices(nil, []LevelModelChoice{{Tool: "claude-code", Provider: "anthropic", LevelRank: c.rank, ModelID: c.choice}}, nil)
		if len(out) != 1 || out[0].ID != c.id || out[0].Effort != c.effort || out[0].LevelID() != c.choice {
			t.Errorf("%s: %+v, want %s at %q listed as %s", name, out, c.id, c.effort, c.choice)
		}
	}
}
