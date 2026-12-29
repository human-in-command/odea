package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func nextVersionWarning() []apiv3.DeckWarning {
	return []apiv3.DeckWarning{{Code: apiv3.DeckWarningNextVersionInDraft, Message: "The human is done with this version of the deck."}}
}

const nextVersionLine = "  once all your changes are in: odea doc ready 88 10"

func TestBlockCommandsSayTheNextVersionWarning(t *testing.T) {
	block := v3fake.Block(412, 4)
	block.DocumentID = 10
	edited := func(w []apiv3.DeckWarning, seesNow bool) apiv3.BlockEditedResponse {
		return apiv3.BlockEditedResponse{BlockResponse: block, HumanSeesChangeNow: seesNow, Warnings: w}
	}
	cases := []struct {
		name string
		a    A
		text *string
	}{
		{"edit", A{"operation": grammar.Str("edit"), "thread": grammar.Int64(88), "n": grammar.Int64(412), "version": grammar.Int64(3)}, txt("Neuf")},
		{"move", A{"operation": grammar.Str("move"), "thread": grammar.Int64(88), "n": grammar.Int64(412), "version": grammar.Int64(3), "after": grammar.Int64(409)}, nil},
		{"archive", A{"operation": grammar.Str("archive"), "thread": grammar.Int64(88), "n": grammar.Int64(412), "version": grammar.Int64(3)}, nil},
		{"restore", A{"operation": grammar.Str("restore"), "thread": grammar.Int64(88), "n": grammar.Int64(412), "version": grammar.Int64(3)}, nil},
	}
	for _, c := range cases {
		t.Run(c.name+" with the warning", func(t *testing.T) {
			g, _ := fakeOperations(edited(nextVersionWarning(), false), nil)
			out, err := g.block(c.a, c.text)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.Text, nextVersionLine) {
				t.Errorf("the warning and its command are missing: %q", out.Text)
			}
			if strings.Contains(out.Text, "the human sees this change now") {
				t.Errorf("draft/hidden deck must not say the human sees the change: %q", out.Text)
			}
		})
		t.Run(c.name+" seen now without second read", func(t *testing.T) {
			g := &Operations{call: v3fake.Call(t, func(method, _ string, _ any) (any, error) {
				if method == "GET" {
					t.Fatal("unexpected GET after write")
				}
				return edited(nil, true), nil
			})}
			g.raw = rawOf(g.call)
			out, err := g.block(c.a, c.text)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.Text, "the human sees this change now") {
				t.Errorf("a delivered deck shows the change at once: %q", out.Text)
			}
			if strings.Contains(out.Text, "once all your changes are in") {
				t.Errorf("no warning expected: %q", out.Text)
			}
		})
		t.Run(c.name+" not seen now (archived or closed thread)", func(t *testing.T) {
			g, _ := fakeOperations(edited(nil, false), nil)
			out, err := g.block(c.a, c.text)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.Text, "the human sees this change now") {
				t.Errorf("archived deck or closed thread must not say the human sees the change: %q", out.Text)
			}
		})
	}
}

func TestBlockAddSaysTheNextVersionWarning(t *testing.T) {
	created := apiv3.BlockCreatedResponse{ID: 412, Version: 1, DocumentID: 10, Type: apiv3.BlockTypeText, Position: 2,
		Warnings: nextVersionWarning()}
	g, _ := fakeOperations(created, nil)
	out, err := g.blockAdd(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(10)}, txt("Texte"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, nextVersionLine) {
		t.Errorf("block add must name the command: %q", out.Text)
	}
}

func TestShownDocLinesDestination(t *testing.T) {
	g := &Operations{}
	docsOnly := g.shownDocLines("88", "10", nil, true, true)
	if len(docsOnly) != 1 || !strings.Contains(docsOnly[0], "visible in Documents and the thread only") || !strings.Contains(docsOnly[0], "[[doc:88/10|…]]") {
		t.Errorf("unexpected docsOnly lines: %q", docsOnly)
	}
	forYou := g.shownDocLines("88", "10", nil, true, false)
	if len(forYou) != 1 || forYou[0] != "  the human sees this change now" {
		t.Errorf("unexpected forYou lines: %q", forYou)
	}
}

func withWarnings(t *testing.T, o *pyjson.Object, w []apiv3.DeckWarning) *pyjson.Object {
	t.Helper()
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := pyjson.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	o.Set("warnings", loaded)
	return o
}

func TestBlockAddFileSaysTheNextVersionWarning(t *testing.T) {
	cases := []struct {
		grouped bool
		line    string
	}{
		{false, "(thread line #95)"},
		{true, "(thread line #95, grouped)"},
	}
	for _, c := range cases {
		g, _, _ := fileOperations(t, withWarnings(t, fileResponse(c.grouped), nextVersionWarning()))
		path := testFilePath(t, "a.png", "\x89PNG")
		out, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str(path)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "ok block #414 v1 · file #90 écran avant.png · 240 KB · deck #7 · position 2 · thread 88 " + c.line +
			"\nwarning: The human is done with this version of the deck.\n  once all your changes are in: odea doc ready 88 7"
		if out.Text != want {
			t.Errorf("grouped %v\n got %q\nwant %q", c.grouped, out.Text, want)
		}
	}
}
