package content

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

func TestDeckChoicesToJSONMarksDefaultsOnly(t *testing.T) {
	given := append(domain.DefaultDeckChoices(), domain.DeckChoice{Key: "garder", Label: "Garder"})
	out := deckChoicesToJSON(given)
	wantDefault := []bool{true, true, true, false}
	for i, choice := range out {
		if choice.Default != wantDefault[i] {
			t.Errorf("choice %d (%q %q): default = %v, want %v", i, choice.Key, choice.Label, choice.Default, wantDefault[i])
		}
	}
	if !out[1].Resume {
		t.Errorf("Reprendre lost its resume flag: %+v", out[1])
	}
}

func TestDeckChoiceRoutesAgreeOnKeyAndResume(t *testing.T) {
	variants := []string{
		`"À refaire*"`,
		`{"label":"À refaire","resume":true}`,
		`{"key":"a_refaire","label":"À refaire","resume":true}`,
	}
	for _, variant := range variants {
		raw := []json.RawMessage{json.RawMessage(variant), json.RawMessage(`"Garder"`)}
		choices, err := DecodeDeckChoices(raw)
		if err != nil {
			t.Fatalf("DecodeDeckChoices(%s): %v", variant, err)
		}
		validated, ref := domain.ValidateDeckChoices(choices)
		if ref != nil {
			t.Fatalf("ValidateDeckChoices(%s): %v", variant, ref)
		}
		if validated[0].Key != "to_redo" || !validated[0].Resume || validated[0].Label != "À refaire" {
			t.Errorf("%s: got %+v, want key to_redo, resume true, label À refaire", variant, validated[0])
		}
	}
}
