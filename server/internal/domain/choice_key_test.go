package domain

import (
	"encoding/json"
	"testing"
)

func TestChoiceKeyOfFoldsAccents(t *testing.T) {
	cases := []struct {
		label string
		want  string
	}{
		{"À refaire", "to_redo"},
		{"a refaire", "to_redo"},
		{"A REFAIRE", "to_redo"},
		{"Écarté", "discarded"},
		{"Retenu", "kept"},
		{"Éléphant volant", "elephant_volant"},
		{"Oui, plus tard", "oui_plus_tard"},
		{"  Garder  ", "garder"},
		{"Où-là_ici", "ou_la_ici"},
		{"Ça", "ca"},
		{"Plus  tard", "plus_tard"},
	}
	for _, tc := range cases {
		if got := ChoiceKeyOf(tc.label); got != tc.want {
			t.Errorf("ChoiceKeyOf(%q) = %q, want %q", tc.label, got, tc.want)
		}
	}
}

func TestChoiceKeyOfCapsLength(t *testing.T) {
	long := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if got := ChoiceKeyOf(long); len(got) != choiceKeyMaxLen {
		t.Fatalf("ChoiceKeyOf long label: got %d characters, want %d", len(got), choiceKeyMaxLen)
	}
}

func TestChoiceKeysAgreeAcrossRoutes(t *testing.T) {
	labelOnly, ref := ValidateDeckChoices([]DeckChoice{{Label: "À refaire"}, {Label: "Garder"}})
	if ref != nil {
		t.Fatalf("label-only choices refused: %v", ref)
	}
	fromOldConnector, ref := ValidateDeckChoices([]DeckChoice{{Key: "a_refaire", Label: "À refaire"}, {Key: "garder", Label: "Garder"}})
	if ref != nil {
		t.Fatalf("keyed choices refused: %v", ref)
	}
	if labelOnly[0].Key != "to_redo" || labelOnly[0].Key != fromOldConnector[0].Key {
		t.Fatalf("accented label: label-only key %q, old connector key %q, want both to_redo",
			labelOnly[0].Key, fromOldConnector[0].Key)
	}
	if labelOnly[1].Key != fromOldConnector[1].Key {
		t.Fatalf("plain label: keys differ: %q vs %q", labelOnly[1].Key, fromOldConnector[1].Key)
	}
}

func TestDecodeDeckChoiceLabelOnlyUsesServerKey(t *testing.T) {
	var bare DeckChoice
	if err := json.Unmarshal([]byte(`"À refaire"`), &bare); err != nil {
		t.Fatalf("unmarshal bare label: %v", err)
	}
	if bare.Key != "to_redo" || bare.Label != "À refaire" {
		t.Fatalf("bare label: got key %q label %q, want to_redo / À refaire", bare.Key, bare.Label)
	}
	var obj DeckChoice
	if err := json.Unmarshal([]byte(`{"label": "À refaire", "resume": true}`), &obj); err != nil {
		t.Fatalf("unmarshal label object: %v", err)
	}
	if obj.Key != "to_redo" || !obj.Resume {
		t.Fatalf("label object without key: got %+v", obj)
	}
}

func TestIsDefaultDeckChoice(t *testing.T) {
	for _, def := range DefaultDeckChoices() {
		if !IsDefaultDeckChoice(def) {
			t.Errorf("default choice %+v not marked default", def)
		}
	}
	authored := []DeckChoice{
		{Key: "garder", Label: "Garder"},
		{Key: "kept", Label: "Keep"},
		{Key: "kept", Label: "retenu"},
		{Key: "to_redo", Label: "Reprendre pas"},
	}
	for _, choice := range authored {
		if IsDefaultDeckChoice(choice) {
			t.Errorf("authored choice %+v marked default", choice)
		}
	}
}

func TestStoredChoicesKeepTheirKeys(t *testing.T) {
	stored := []byte(`[{"key":"kept","label":"Garder","resume":false},{"key":"refaire","label":"Refaire","resume":true}]`)
	got := ParseDeckChoices(stored)
	if len(got) != 2 || got[0].Key != "kept" || got[1].Key != "refaire" || !got[1].Resume {
		t.Fatalf("stored choices changed on read: %+v", got)
	}
	if !IsDefaultDeckChoice(got[0]) || IsDefaultDeckChoice(got[1]) {
		t.Fatalf("stored default marking wrong: %+v", got)
	}
}
