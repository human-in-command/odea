package orchestration

import (
	"slices"
	"testing"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

func TestBothViewsReturnEveryLevelChoice(t *testing.T) {
	choices := []domain.LevelModelChoice{
		{Tool: "gemini", Provider: "google", QuotaKey: "gemini", LevelRank: 40, ModelID: "gemini-4-neon-high"},
		{Tool: "gemini", Provider: "google", QuotaKey: "claude-gpt", LevelRank: 40, Default: true},
	}
	want := []modelSelectionChoiceItemJSON{
		{Tool: "gemini", Provider: "google", QuotaKey: "gemini", Rank: 40, ModelID: "gemini-4-neon-high"},
		{Tool: "gemini", Provider: "google", QuotaKey: "claude-gpt", Rank: 40, Default: true},
	}

	selection := renderModelSelectionView(orchestrationapp.ModelSelectionView{Choices: choices})
	if !slices.Equal(selection.Choices, want) {
		t.Errorf("model selection choices = %+v, want %+v", selection.Choices, want)
	}
	panel := levelsPanelToJSON(orchestrationapp.LevelsPanelView{Choices: choices}, nil, nil)
	if !slices.Equal(panel.Choices, want) {
		t.Errorf("levels panel choices = %+v, want %+v", panel.Choices, want)
	}
}
