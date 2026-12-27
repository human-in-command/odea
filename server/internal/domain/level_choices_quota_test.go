package domain

import (
	"slices"
	"testing"
)

func TestQuotaLevelChoices(t *testing.T) {
	t.Parallel()

	model := func(id string) AvailableModel {
		return AvailableModel{ID: id, Account: "google", Tool: "gemini", Rank: ExpertRank}
	}
	catalog := []AvailableModel{
		model("gemini-4-neon-high"), model("gemini-4-neon-low"),
		model("claude-opus-5-5"), model("claude-sonnet-4-6"),
	}
	wide := func(modelID string) LevelModelChoice {
		return LevelModelChoice{Tool: "gemini", Provider: "google", LevelRank: ExpertRank, ModelID: modelID}
	}
	quota := func(key, modelID string) LevelModelChoice {
		c := wide(modelID)
		c.QuotaKey = key
		return c
	}
	restored := quota("gemini", "")
	restored.Default = true

	for _, tc := range []struct {
		name    string
		choices []LevelModelChoice
		want    []string
	}{
		{"a gemini choice leaves claude as it was", []LevelModelChoice{quota("gemini", "gemini-4-neon-low")},
			[]string{"claude-opus-5-5", "claude-sonnet-4-6", "gemini-4-neon-low"}},
		{"no model empties one quota only", []LevelModelChoice{quota("gemini", "")},
			[]string{"claude-opus-5-5", "claude-sonnet-4-6"}},
		{"a provider-wide choice alone keeps its effect", []LevelModelChoice{wide("claude-opus-5-5")},
			[]string{"claude-opus-5-5"}},
		{"the quota choice wins over the provider-wide one", []LevelModelChoice{wide("claude-opus-5-5"), quota("gemini", "gemini-4-neon-low")},
			[]string{"claude-opus-5-5", "gemini-4-neon-low"}},
		{"a restored quota ignores the provider-wide choice", []LevelModelChoice{wide("claude-opus-5-5"), restored},
			[]string{"claude-opus-5-5", "gemini-4-neon-high", "gemini-4-neon-low"}},
	} {
		got := ServedLevelIDs(ApplyLevelChoices(catalog, tc.choices, nil), ExpertRank)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: served = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestHiddenProviderChoiceNamesNothing(t *testing.T) {
	t.Parallel()

	hidden := LevelModelChoice{Tool: "gemini", Provider: "google", LevelRank: MaxRank, ModelID: "gemini-9-unlisted"}
	restored := LevelModelChoice{Tool: "gemini", Provider: "google", QuotaKey: "gemini", LevelRank: MaxRank, Default: true}
	choices := []LevelModelChoice{hidden, restored}
	entry := AvailableModel{ID: hidden.ModelID, Account: "google", Tool: "gemini"}

	if got := HighestChosenLevel(choices, entry); got != 0 {
		t.Errorf("HighestChosenLevel = %d, want 0", got)
	}
	legacy := []UserLevelOverride{{Tool: "gemini", Provider: "google", ModelID: hidden.ModelID, Rank: 0}}
	if !NamedModelDisabled("gemini", hidden.ModelID, "", "google", choices, legacy) {
		t.Error("a hidden choice lifted the rank-0 row")
	}
	if got := ApplyLevelChoices(nil, choices, nil); len(got) != 0 {
		t.Errorf("hidden or restored choices added candidates: %+v", got)
	}
}

func TestLevelChoiceFitsQuota(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		provider, quota, model string
		want                   bool
	}{
		{"google", "gemini", "gemini-4-neon-high", true},
		{"google", "claude-gpt", "claude-opus-5-5", true},
		{"google", "gemini", "", true},
		{"google", "gemini", "claude-opus-5-5", false},
		{"google", "opus", "", false},
		{"anthropic", "opus", "claude-opus-5-5", false},
		{"", "gemini", "", false},
	} {
		if got := LevelChoiceFitsQuota(tc.provider, "gemini", tc.quota, tc.model); got != tc.want {
			t.Errorf("LevelChoiceFitsQuota(%q, %q, %q) = %v, want %v", tc.provider, tc.quota, tc.model, got, tc.want)
		}
	}
}

func TestExactProviderChoiceWinsOverEmptyProvider(t *testing.T) {
	t.Parallel()

	catalog := []AvailableModel{
		{ID: "claude-sonnet-5-5", Account: "anthropic", Tool: "claude-code", Rank: BasicRank},
		{ID: "claude-opus-5", Account: "anthropic", Tool: "claude-code", Rank: BasicRank},
	}
	choice := func(provider, modelID string) LevelModelChoice {
		return LevelModelChoice{Tool: "claude-code", Provider: provider, LevelRank: ExpertRank, ModelID: modelID}
	}
	for _, tc := range []struct {
		exact, empty string
		want         []string
	}{
		{"claude-sonnet-5-5", "claude-opus-5", []string{"claude-sonnet-5-5"}},
		{"claude-sonnet-5-5", "", []string{"claude-sonnet-5-5"}},
		{"", "claude-opus-5", nil},
	} {
		choices := []LevelModelChoice{choice("anthropic", tc.exact), choice("", tc.empty)}
		got := ServedLevelIDs(ApplyLevelChoices(catalog, choices, nil), ExpertRank)
		if !slices.Equal(got, tc.want) {
			t.Errorf("exact %q, empty %q: served = %v, want %v", tc.exact, tc.empty, got, tc.want)
		}
		if tc.empty != "" && HighestChosenLevel(choices, catalog[1]) != 0 {
			t.Errorf("exact %q: the empty-provider choice still names its model", tc.exact)
		}
	}
}

func TestNewerModelCarriesItsQuota(t *testing.T) {
	t.Parallel()

	insts := []Installation{newerInstallation(1, "gemini", "gemini-4-hydrogen-high", "gemini-9-hydrogen-high")}
	pinned := LevelModelChoice{Tool: "gemini", Provider: "google", LevelRank: AdvancedRank, ModelID: "gemini-4-hydrogen-high"}
	offers := NewerModels(servingModels(insts, pinned), insts, nil, nil)
	if len(offers) == 0 {
		t.Fatal("no newer model offered")
	}
	for _, offer := range offers {
		if offer.QuotaKey != "gemini" {
			t.Errorf("offer %s: quota_key = %q, want gemini", offer.Model, offer.QuotaKey)
		}
	}
}
