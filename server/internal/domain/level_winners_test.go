package domain

import (
	"slices"
	"testing"
)

func googleLines(rank int) []AvailableModel {
	var out []AvailableModel
	for _, m := range ShippedModels() {
		if m.Tool == "gemini" && m.ServesRank(rank) {
			out = append(out, m)
		}
	}
	return out
}

func servingIDs(models []AvailableModel, rank int) []string {
	var out []string
	for _, m := range models {
		if m.ServesRank(rank) {
			out = append(out, m.ID)
		}
	}
	return out
}

func TestLevelWinnersKeepsOneModelPerQuotaScope(t *testing.T) {
	arb := NewDefaultArbiter()
	for rank, want := range map[int][]string{
		AdvancedRank: {"gemini-4-neon-high", "claude-sonnet-5-5"},
		ExpertRank:   {"claude-opus-5-5", "gemini-4-neon-xhigh"},
	} {
		if got := servingIDs(arb.LevelWinners(googleLines(rank)), rank); !slices.Equal(got, want) {
			t.Errorf("rank %d: winners = %v, want %v", rank, got, want)
		}
	}
}

func TestLevelWinnersRemovesTheLoserFromThatLevelOnly(t *testing.T) {
	first := AvailableModel{ID: "first", Rank: AdvancedRank, Account: "zai", Tool: "zcode"}
	ranged := AvailableModel{ID: "ranged", Rank: BasicRank, UpToRank: AdvancedRank, Account: "zai", Tool: "zcode"}
	got := NewDefaultArbiter().LevelWinners([]AvailableModel{first, ranged})
	if want := []int{BasicRank, StandardRank}; !slices.Equal(got[1].ServedLevels(), want) {
		t.Fatalf("ranged serves %v, want %v", got[1].ServedLevels(), want)
	}
	if !got[0].ServesRank(AdvancedRank) {
		t.Fatalf("the first model of the level lost it: %+v", got[0])
	}
}

func TestLevelWinnersKeepsEveryToolOfTheWinner(t *testing.T) {
	models := []AvailableModel{
		offerOf("opencode", "local", "box/model-a", StandardRank),
		offerOf("pi", "local", "box/model-b", StandardRank),
		offerOf("pi", "local", "box/model-a", StandardRank),
	}
	got := servingIDs(NewDefaultArbiter().LevelWinners(models), StandardRank)
	if want := []string{"box/model-a", "box/model-a"}; !slices.Equal(got, want) {
		t.Fatalf("winners = %v, want the first model under both tools", got)
	}
}

func TestLevelWinnersKeepsOneModelPerSubscription(t *testing.T) {
	a := AvailableModel{ID: "m-1", Rank: ExpertRank, Account: "openai", ToolAccountID: 1, Tool: "codex"}
	b := a
	b.ToolAccountID = 2
	got := NewDefaultArbiter().LevelWinners([]AvailableModel{a, b})
	if !got[0].ServesRank(ExpertRank) || !got[1].ServesRank(ExpertRank) {
		t.Fatalf("two subscriptions each keep their model: %+v", got)
	}
}

func TestChooseTakesTheNextLineAfterARemovedModel(t *testing.T) {
	const google = int64(1)
	lines := googleLines(ExpertRank)
	for i := range lines {
		lines[i].ToolAccountID = google
	}
	accounts := []ToolAccount{{ID: google, Provider: "google"}}
	bound := google
	installations := []Installation{{Tool: "gemini", ToolAccountID: &bound}}
	tried := []TriedAttempt{{Account: google, Model: "claude-opus-5-5"}, {Account: google, Model: "gemini-4-neon-xhigh"}}

	left := FilterModelsForTried(lines, accounts, installations, tried)
	choice := NewDefaultArbiter().Choose(left, nil, ExpertRank, nil)
	if choice == nil || choice.Model.ID != "gemini-4-carbon-high" {
		t.Fatalf("choice = %+v, want gemini-4-carbon-high", choice)
	}
}

func TestLevelWinnersPutsTheOwnersChoiceBeforeAnotherToolsDefault(t *testing.T) {
	arb := NewDefaultArbiter()
	choice := []LevelModelChoice{{Tool: "pi", Provider: "zai", LevelRank: StandardRank, ModelID: "glm-b"}}
	// zcode is the native tool of zai: its default comes before pi's, not before a choice.
	for _, defaultTool := range []string{"opencode", "zcode"} {
		catalog := []AvailableModel{
			offerOf(defaultTool, "zai", "glm-a", StandardRank),
			offerOf("pi", "zai", "glm-b", BasicRank),
		}
		got := servingIDs(arb.LevelWinners(ApplyLevelChoices(catalog, choice, nil)), StandardRank)
		if !slices.Equal(got, []string{"glm-b"}) {
			t.Errorf("%s: launch candidates = %v, want the chosen glm-b", defaultTool, got)
		}
		panel := arb.EvaluateLevelCandidates(catalog, choice, nil, nil, StandardRank, nil, nil)
		if len(panel) != 1 || panel[0].ModelID != "glm-b" {
			t.Errorf("%s: panel candidates = %+v, want the chosen glm-b", defaultTool, panel)
		}
	}
}

func TestLevelWinnersKeepsTheUsualOrderBetweenTwoChoices(t *testing.T) {
	choices := []LevelModelChoice{
		{Tool: "opencode", Provider: "zai", LevelRank: StandardRank, ModelID: "glm-a"},
		{Tool: "zcode", Provider: "zai", LevelRank: StandardRank, ModelID: "glm-b"},
	}
	catalog := []AvailableModel{
		offerOf("opencode", "zai", "glm-a", StandardRank),
		offerOf("zcode", "zai", "glm-b", StandardRank),
	}
	got := servingIDs(NewDefaultArbiter().LevelWinners(ApplyLevelChoices(catalog, choices, nil)), StandardRank)
	if !slices.Equal(got, []string{"glm-b"}) {
		t.Fatalf("winners = %v, want the native tool's choice", got)
	}
}
