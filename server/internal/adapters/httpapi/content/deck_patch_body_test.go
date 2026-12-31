package content

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDeckPatchBodyDeclaresTheKeysTheEditReads(t *testing.T) {
	shape := reflect.TypeFor[deckPatchBody]()
	declared := map[string]json.RawMessage{}
	for index := range shape.NumField() {
		if name := shape.Field(index).Tag.Get("json"); name != "" {
			declared[name] = json.RawMessage("null")
		}
	}
	if _, err := deckQuestionFromPatch(declared); err != nil || len(declared) != 1 {
		t.Fatalf("declared %v: %v", declared, err)
	}
	declared["title"] = json.RawMessage("null")
	if _, err := deckQuestionFromPatch(declared); err == nil {
		t.Fatal("an undeclared key is accepted")
	}
}
