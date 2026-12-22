package content

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func TestEditedBlockRecommended(t *testing.T) {
	two, four := 2, 4
	three := []domain.DeckChoice{{Key: "a"}, {Key: "b"}, {Key: "c"}}
	two2 := []domain.DeckChoice{{Key: "a"}, {Key: "b"}}

	row := contentports.BlockEditRow{Recommended: &two}
	if err := editedBlockRecommended(&row, EditBlockInput{}, three); err != nil || row.Recommended == nil || *row.Recommended != 2 {
		t.Errorf("an edit of the content keeps the recommendation: %v %v", row.Recommended, err)
	}

	row = contentports.BlockEditRow{Recommended: &two}
	if err := editedBlockRecommended(&row, EditBlockInput{RecommendedSet: true}, three); err != nil || row.Recommended != nil {
		t.Errorf("null removes it: %v %v", row.Recommended, err)
	}

	row = contentports.BlockEditRow{}
	if err := editedBlockRecommended(&row, EditBlockInput{RecommendedSet: true, Recommended: &four}, three); err == nil {
		t.Error("4 of 3 choices must be refused")
	}

	row = contentports.BlockEditRow{Recommended: &two}
	if err := editedBlockRecommended(&row, EditBlockInput{RecommendedSet: true, Recommended: &two}, two2); err != nil || *row.Recommended != 2 {
		t.Errorf("2 of 2 passes: %v %v", row.Recommended, err)
	}

	row = contentports.BlockEditRow{Recommended: &two}
	replaced := []json.RawMessage{}
	if err := editedBlockRecommended(&row, EditBlockInput{Choices: &replaced}, two2); err != nil || row.Recommended != nil {
		t.Errorf("replacing the choices removes a recommendation it no longer matches: %v %v", row.Recommended, err)
	}
}
