package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func pinnedDoc(title string, pinned string) *pyjson.Object {
	return v3fake.JSON(v3fake.PinnedDocument(954, title, pinned))
}

func TestPinAndUnpinDocument(t *testing.T) {
	g, seenSet := responses(pinnedDoc("Cadre", ""), pinnedDoc("Cadre", "2026-11-26T18:50:00Z"))
	output, err := g.pinDoc(A{"thread": grammar.Int64(42), "kind": grammar.Str("document"), "n": grammar.Int64(954)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "\"Cadre\" pinned (📌 given to read at handoffs)" {
		t.Errorf("sortie : %q", output.Text)
	}
	if len(*seenSet) != 2 || (*seenSet)[0].path != "/api/v3/threads/42/documents/954" || (*seenSet)[1].path != "/api/v3/threads/42/documents/954/pin" {
		t.Fatalf("appels : %+v", *seenSet)
	}

	le := "2026-11-26T18:50:00Z"
	g2, _ := responses(pinnedDoc("Cadre", le), pinnedDoc("Cadre", le))
	if s2, err := g2.pinDoc(A{"thread": grammar.Int64(42), "kind": grammar.Str("document"), "n": grammar.Int64(954)}, nil); err != nil || s2.Text != "already pinned" {
		t.Fatalf("déjà épinglé : %+v / %v", s2, err)
	}

	g3, seen3 := responses(v3fake.JSON(v3fake.PinnedDeck(7, "Plan", le)), v3fake.JSON(v3fake.PinnedDeck(7, "Plan", "")))
	if s3, err := g3.unpinDoc(A{"thread": grammar.Int64(42), "kind": grammar.Str("deck"), "n": grammar.Int64(7)}, nil); err != nil || s3.Text != "\"Plan\" unpinned" {
		t.Fatalf("désépingler : %+v / %v", s3, err)
	}
	if (*seen3)[1].path != "/api/v3/threads/42/decks/7/unpin" {
		t.Fatalf("chemin travail : %+v", (*seen3)[1])
	}
}

func TestDocumentsPinnedFirstAndDepositPin(t *testing.T) {
	recent := v3fake.Document(960, 1, "Note récente", "")
	recent.Author, recent.CreatedAt = v3fake.Actor("a@host"), "2026-11-26T19:00:00Z"
	frame := v3fake.PinnedDocument(954, "Cadre", "2026-11-26T18:50:00Z")
	frame.Author, frame.CreatedAt = v3fake.Actor("b@host"), "2026-11-26T18:00:00Z"
	items := v3fake.JSON(apiv3.DocumentListResponse{Items: []apiv3.DocumentListItemResponse{
		{DocumentResponse: recent}, {DocumentResponse: frame}}})
	g, _ := responses(items)
	output, err := g.documents(A{"thread": grammar.Int64(42)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(output.Text, "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "#954 \"Cadre\" · 📌 pinned") {
		t.Fatalf("ordre et marque épinglé : %q", output.Text)
	}

	txt := "# Contenu"
	gDep, seenRepos := responses(v3fake.JSON(v3fake.PinnedDocument(955, "Référentiel", "2026-11-26T19:05:00Z")))
	sDep, err := gDep.deposit(A{"thread": grammar.Int64(42), "title": grammar.Str("Référentiel"), "pin": grammar.Bool(true)}, &txt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sDep.Text, "📌 pinned") {
		t.Errorf("sortie deposer --epingler : %q", sDep.Text)
	}
	body := pyjson.Obj((*seenRepos)[0].body)
	if !pyjson.Truthy(body.Get("pinned")) {
		t.Errorf("corps sans pinned=true : %+v", body)
	}
}

func TestGrammarPinDocument(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	r, err := gr.Parse([]string{"epingler-document", "42", "document", "954"})
	if err != nil || r.Command != "pin-document" || r.Args.String("kind") != "document" {
		t.Fatalf("analyse : %+v / %v", r, err)
	}
	r2, err := gr.Parse([]string{"desepingler-document", "42", "travail", "7"})
	if err != nil || r2.Args.String("kind") != "deck" {
		t.Fatalf("alias travail -> assemblage : %+v / %v", r2, err)
	}
}
