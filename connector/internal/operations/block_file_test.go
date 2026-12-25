package operations

import (
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

// `odea bloc ajouter <fil> <doc> --fichier <chemin>` drops the file
// directly in the document (route .../travail/<doc>/fichiers, raw body),
// without a message in the thread. Neither server nor socket: the deposit is
// an injected function.

func fileOperations(t *testing.T, rep any) (*Operations, *[]seenSend, *[]seenCall) {
	t.Helper()
	sends, calls := &[]seenSend{}, &[]seenCall{}
	g := &Operations{
		depositFile: v3fake.Deposit(t, func(path string, bytesList []byte) (any, error) {
			*sends = append(*sends, seenSend{path, bytesList})
			return rep, nil
		}),
		call: v3fake.Call(t, func(method, path string, body any) (any, error) {
			*calls = append(*calls, seenCall{method, path, body})
			return nil, nil
		}),
	}
	return g, sends, calls
}

func fileResponse(grouped bool) *pyjson.Object {
	b := block(414, 1)
	b.Set("type", "attachment")
	b.Set("content", nil)
	b.Set("attachment", pyjson.O("id", int64(90), "name", "écran avant.png", "type", "image/png",
		"size", int64(245760), "deleted", false))
	return pyjson.O("block", b, "line", pyjson.O("id", int64(95), "grouped", grouped))
}

func TestBlockAddFile(t *testing.T) {
	g, sends, calls := fileOperations(t, fileResponse(false))
	path := testFilePath(t, "écran avant.png", "\x89PNG\r\n\x1a\nxx")
	output, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str(path),
		"caption": grammar.Str("L'écran avant"), "after": grammar.Int64(412)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].method != "GET" || len(*sends) != 1 {
		t.Fatalf("appels %+v, envois %d", *calls, len(*sends))
	}
	e := (*sends)[0]
	want := "/api/v3/threads/88/decks/7/files?name=%C3%A9cran+avant.png&caption=L%27%C3%A9cran+avant&after=412"
	if e.path != want {
		t.Errorf("chemin\n got %s\nwant %s", e.path, want)
	}
	if string(e.bytesList) != "\x89PNG\r\n\x1a\nxx" {
		t.Errorf("octets : %q", e.bytesList)
	}
	expected := "ok block #414 v1 · file #90 écran avant.png · 240 KB · deck #7 · position 2 · thread 88 (thread line #95)"
	if output.Text != expected {
		t.Errorf("sortie\n got %q\nwant %q", output.Text, expected)
	}
}

func TestBlockAddFileGrouped(t *testing.T) {
	g, _, _ := fileOperations(t, fileResponse(true))
	path := testFilePath(t, "a.png", "\x89PNG")
	output, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str(path),
		"secret_ok": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(output.Text, "(thread line #95, grouped)") {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestBlockAddFileExclusive(t *testing.T) {
	g, sends, calls := fileOperations(t, nil)
	path := testFilePath(t, "a.png", "\x89PNG")
	for _, c := range []struct {
		a    A
		text *string
	}{
		{A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str(path), "attachment": grammar.Int64(43)}, nil},
		{A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7), "file": grammar.Str(path)}, txt("du texte")},
	} {
		if _, err := g.block(c.a, c.text); err == nil {
			t.Errorf("%v accepté", c.a)
		}
	}
	if len(*sends)+len(*calls) != 0 {
		t.Errorf("envoyé malgré le refus : %d dépôts, %d appels", len(*sends), len(*calls))
	}
}

func TestBlockAddFileNotFound(t *testing.T) {
	g, sends, _ := fileOperations(t, nil)
	_, err := g.block(A{"operation": grammar.Str("add"), "thread": grammar.Int64(88), "n": grammar.Int64(7),
		"file": grammar.Str(testFilePath(t, "a.png", "x") + ".absent")}, nil)
	if err == nil || len(*sends) != 0 {
		t.Errorf("fichier absent : %v, %d dépôt(s)", err, len(*sends))
	}
}
