package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestDocAddSectionSaysTheNextVersionWarning(t *testing.T) {
	created := apiv3.BlockCreatedResponse{ID: 412, Version: 1, DocumentID: 10, Type: apiv3.BlockTypeSection, Position: 1,
		Warnings: nextVersionWarning()}
	g := &Operations{call: v3fake.Call(nil, func(method, path string, body any) (any, error) {
		if method == "POST" {
			return created, nil
		}
		return v3fake.Deck(10, "Plan de recette"), nil
	})}
	g.raw = rawOf(g.call)
	out, err := g.docAdd(A{"section": grammar.Str("Chapitre 2")}, []string{"88", "10"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, nextVersionLine) {
		t.Errorf("a section must say the warning and its command: %q", out.Text)
	}
}

func TestDocAddFileSaysTheNextVersionWarning(t *testing.T) {
	reply := withWarnings(t, fileResponse(false), nextVersionWarning())
	g := &Operations{
		call: v3fake.Call(nil, func(method, path string, body any) (any, error) {
			return v3fake.Deck(10, "Plan de recette"), nil
		}),
		depositFile: v3fake.Deposit(nil, func(path string, bytesList []byte) (any, error) {
			return reply, nil
		}),
	}
	g.raw = rawOf(g.call)
	out, err := g.docAdd(A{"file": grammar.StrList(testFilePath(t, "a.png", "\x89PNG"))}, []string{"88", "10"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, nextVersionLine) {
		t.Errorf("a file must say the warning and its command: %q", out.Text)
	}
}
