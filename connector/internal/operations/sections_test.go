package operations

import (
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

// Sections (`bloc ajouter --section`, "══ section" reading), `bloc deplacer
// --avec-blocs`, `bloc restaurer`, `travail lire --section`.

func sectionBlock(id int64) apiv3.BlockResponse {
	heading, content := "Contexte", "## Contexte\n\nAvant de trancher."
	description := "Avant de trancher."
	block := v3fake.Block(id, 1)
	block.Type, block.Position, block.Heading = apiv3.BlockTypeSection, 1, &heading
	block.Content, block.Description = &content, &description
	return block
}

func section(id int64) *pyjson.Object { return v3fake.JSON(sectionBlock(id)) }

func TestBlockAddSection(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.BlockCreated(sectionBlock(414)), nil)
	output, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "section": grammar.Str("Contexte"),
		"after": grammar.Int64(0)}, txt("Avant de trancher.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok section #414 v1 · deck #7 · position 1 · thread 88" {
		t.Errorf("sortie : %q", output.Text)
	}
	if got := jsonBody((*seenSet)[0].body); got != `{"type": "section", "content": "## Contexte\n\nAvant de trancher.", "after": 0}` {
		t.Errorf("corps : %s", got)
	}
}

func TestBlockAddSectionWithoutDescription(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.BlockCreated(sectionBlock(414)), nil)
	if _, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "section": grammar.Str("Contexte")}, nil); err != nil {
		t.Fatal(err)
	}
	if got := jsonBody((*seenSet)[0].body); got != `{"type": "section", "content": "## Contexte"}` {
		t.Errorf("corps : %s", got)
	}
}

func TestBlockAddSectionRefusal(t *testing.T) {
	g, seenSet := fakeOperations(nil, nil)
	// --section carries an attachment (--fichier or --piece), not both.
	for _, a := range []A{
		{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str("x.png"), "attachment": grammar.Int64(43)},
		{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str("x.png"), "attachment": grammar.Int64(43)},
	} {
		if _, err := g.block(a, nil); err == nil {
			t.Errorf("%v accepté", a)
		}
	}
	if len(*seenSet) != 0 {
		t.Errorf("appels : %+v", *seenSet)
	}
}

// The attachment a section carries. With --piece already attached, the body
// of the addition carries it; with --fichier, it is first dropped in the
// thread (same route as odea joindre), then the section embeds it.
func TestBlockAddSectionAttachment(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.BlockCreated(sectionBlock(415)), nil)
	output, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "section": grammar.Str("Contexte"),
		"attachment": grammar.Int64(90), "caption": grammar.Str("L'écran avant")}, txt("Ce qui encadre le choix.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok section #415 v1 · deck #7 · position 1 · thread 88" {
		t.Errorf("sortie : %q", output.Text)
	}
	if got := jsonBody((*seenSet)[0].body); got != `{"type": "section", "content": "## Contexte\n\nCe qui encadre le choix.", "attachment": 90, "caption": "L'écran avant"}` {
		t.Errorf("corps : %s", got)
	}
}

func TestBlockAddSectionFile(t *testing.T) {
	sends, calls := &[]seenSend{}, &[]seenCall{}
	attachment := v3fake.JSON(v3fake.Upload(91, "avant.png", "image/png", 245760))
	added, caption := sectionBlock(415), "L'écran avant"
	added.Attachment = &apiv3.BlockAttachment{ID: 91, Name: "avant.png", Type: "image/png", Size: 245760}
	added.Caption = &caption
	renderedOne := v3fake.BlockCreated(added)
	g := &Operations{
		depositFile: v3fake.Deposit(t, func(path string, bytesList []byte) (any, error) {
			*sends = append(*sends, seenSend{path, bytesList})
			return attachment, nil
		}),
		call: v3fake.Call(t, func(method, path string, body any) (any, error) {
			*calls = append(*calls, seenCall{method, path, body})
			if method == "GET" {
				return nil, nil
			}
			return renderedOne, nil
		}),
	}
	path := testFilePath(t, "avant.png", "\x89PNG\r\n\x1a\nxx")
	output, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "section": grammar.Str("Contexte"),
		"file": grammar.Str(path), "caption": grammar.Str("L'écran avant")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(*sends) != 1 {
		t.Fatalf("dépôts : %+v", *sends)
	}
	if want := "/api/v3/threads/88/attachments?name=avant.png"; (*sends)[0].path != want {
		t.Errorf("dépôt : %s", (*sends)[0].path)
	}
	if len(*calls) != 2 || (*calls)[1].method != "GET" {
		t.Fatalf("appels : %+v", *calls)
	}
	v := (*calls)[0]
	if v.path != "/api/v3/threads/88/decks/7/blocks" ||
		jsonBody(v.body) != `{"type": "section", "content": "## Contexte", "attachment": 91, "caption": "L'écran avant"}` {
		t.Errorf("appel : %s %s", v.path, jsonBody(v.body))
	}
	if output.Text != "ok section #415 v1 · file #91 avant.png · 240 KB · deck #7 · position 1 · thread 88" {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestDeckReadSectionAttachment(t *testing.T) {
	attached, caption := sectionBlock(414), "L'écran avant"
	attached.Attachment = &apiv3.BlockAttachment{ID: 90, Name: "avant.png", Type: "image/png", Size: 245760}
	attached.Caption = &caption
	deck := apiv3.DeckDetailResponse{DeckResponse: apiv3.DeckResponse{ID: 9, Title: "Thème", Owner: v3fake.Actor("nexus@host"),
		BlockCount: 1, Blocks: &[]apiv3.BlockResponse{attached}}}
	g, _ := fakeOperations(v3fake.JSON(deck), nil)
	output, err := g.work(A{"operation": grammar.Str("read"), "thread": grammar.Int64(88), "d": grammar.Int64(9)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.Text, "══ section #414 · Contexte · v1 · nexus@host\nAvant de trancher.\n[attachment #90 · avant.png · image/png] L'écran avant") {
		t.Errorf("section à pièce absente de\n%s", output.Text)
	}
}

func TestBlockMoveWithBlocks(t *testing.T) {
	g, seenSet := fakeOperations(section(414), nil)
	if _, err := g.block(A{"operation": grammar.Str("move"), "thread": grammar.Int64(88), "n": grammar.Int64(414), "version": grammar.Int64(1),
		"after": grammar.Int64(420), "with_blocks": grammar.Bool(true)}, nil); err != nil {
		t.Fatal(err)
	}
	v := (*seenSet)[0]
	if v.path != "/api/v3/threads/88/blocks/414/move" ||
		jsonBody(v.body) != `{"version": 1, "after": 420, "with_blocks": true}` {
		t.Errorf("appel : %+v %s", v, jsonBody(v.body))
	}
}

func TestBlockRestore(t *testing.T) {
	g, seenSet := fakeOperations(block(412, 7), nil)
	output, err := g.block(A{"operation": grammar.Str("restore"), "thread": grammar.Int64(88), "n": grammar.Int64(412), "version": grammar.Int64(6)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok block #412 restored (v7) · thread 88" {
		t.Errorf("sortie : %q", output.Text)
	}
	v := (*seenSet)[0]
	if v.method != "POST" || v.path != "/api/v3/threads/88/blocks/412/restore" ||
		jsonBody(v.body) != `{"version": 6}` {
		t.Errorf("appel : %+v %s", v, jsonBody(v.body))
	}
	if _, err := g.block(A{"operation": grammar.Str("restore"), "thread": grammar.Int64(88), "n": grammar.Int64(412)}, nil); err == nil ||
		!strings.Contains(err.Error(), "version") {
		t.Errorf("restaurer sans --version : %v", err)
	}
}

func TestDeckReadSections(t *testing.T) {
	b := block(415, 2)
	b.Set("status", "je_ne_sais_pas")
	b.Set("choices", []any{
		pyjson.O("key", "yes", "label", "Oui", "resume", false),
		pyjson.O("key", "je_ne_sais_pas", "label", "Je ne sais pas", "resume", true)})
	rep := pyjson.O("id", int64(9), "title", "Thème", "owner", pyjson.O("handle", "nexus@host"),
		"block_count", int64(2), "blocks", []any{section(414), b})
	g, seenSet := fakeOperations(rep, nil)
	output, err := g.work(A{"operation": grammar.Str("read"), "thread": grammar.Int64(88), "d": grammar.Int64(9), "section": grammar.Int64(414)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if (*seenSet)[0].path != "/api/v3/threads/88/decks/9?section=414" {
		t.Errorf("chemin : %s", (*seenSet)[0].path)
	}
	for _, expected := range []string{"choices: Oui | Je ne sais pas*",
		"══ section #414 · Contexte · v1 · nexus@host\nAvant de trancher.",
		"── block #415 · v2 · je ne sais pas · nexus@host"} {
		if !strings.Contains(output.Text, expected) {
			t.Errorf("%q absent de\n%s", expected, output.Text)
		}
	}
}
