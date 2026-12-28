package operations

import (
	"encoding/json"
	"os"
	"testing"

	"odea/shared/apiv3"
)

func TestDocumentQuestionGrammarMatchesSharedLimit(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../grammar/documents.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	max, found := grammarOptionMax(doc, "--question")
	if !found {
		t.Fatal("documents.json declares no --question option")
	}
	if int64(max) != apiv3.DeckQuestionMaxLen {
		t.Fatalf("documents.json --question max = %v, want apiv3.DeckQuestionMaxLen = %d", max, apiv3.DeckQuestionMaxLen)
	}
}

func grammarOptionMax(node any, flag string) (float64, bool) {
	switch x := node.(type) {
	case map[string]any:
		if flags, ok := x["flags"].([]any); ok {
			for _, f := range flags {
				if f == flag {
					max, ok := x["max"].(float64)
					return max, ok
				}
			}
		}
		for _, v := range x {
			if m, ok := grammarOptionMax(v, flag); ok {
				return m, true
			}
		}
	case []any:
		for _, v := range x {
			if m, ok := grammarOptionMax(v, flag); ok {
				return m, true
			}
		}
	}
	return 0, false
}

func TestWakeCommandTextGrammarMatchesSharedLimit(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../grammar/threads.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Commands []struct {
			Name string `json:"name"`
			Args []struct {
				Name string  `json:"name"`
				Max  float64 `json:"max"`
			} `json:"args"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range doc.Commands {
		if cmd.Name != "wake" {
			continue
		}
		for _, arg := range cmd.Args {
			if arg.Name == "text" {
				if int64(arg.Max) != apiv3.WakeupCommandTextMaxLen {
					t.Fatalf("threads.json wake text max = %v, want apiv3.WakeupCommandTextMaxLen = %d", arg.Max, apiv3.WakeupCommandTextMaxLen)
				}
				return
			}
		}
	}
	t.Fatal("threads.json: the wake command declares no text argument under args")
}
