package operations

import (
	"odea/connector/internal/grammar"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

// "Resolved": `odea bloc resoudre|rouvrir <fil> <remarque>`, without a body
// and without --version; already in that state, the output says so. Reading
// marks a resolved remark "(résolue)".

func TestBlockResolve(t *testing.T) {
	g, seenSet := fakeOperations(pyjson.O("remark", pyjson.O("id", int64(5), "resolved_at", "2026-10-10T14:00:00Z"),
		"already", false), nil)
	output, err := g.block(A{"operation": grammar.Str("resolve"), "thread": grammar.Int64(88), "n": grammar.Int64(5)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok remark #5 resolved · thread 88" {
		t.Errorf("sortie : %q", output.Text)
	}
	v := (*seenSet)[0]
	if v.method != "POST" || v.path != "/api/v3/threads/88/remarks/5/resolve" || v.body != nil {
		t.Errorf("appel : %+v", v)
	}
}

func TestBlockReopen(t *testing.T) {
	g, seenSet := fakeOperations(pyjson.O("remark", pyjson.O("id", int64(5)), "already", false), nil)
	output, err := g.block(A{"operation": grammar.Str("reopen"), "thread": grammar.Int64(88), "n": grammar.Int64(5)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok remark #5 reopened · thread 88" || (*seenSet)[0].path != "/api/v3/threads/88/remarks/5/reopen" {
		t.Errorf("%q / %s", output.Text, (*seenSet)[0].path)
	}
}

func TestBlockResolveAlready(t *testing.T) {
	for action, expected := range map[string]string{
		"resolve": "remark #5 already resolved: nothing changed · thread 88",
		"reopen":  "remark #5 already open: nothing changed · thread 88",
	} {
		g, _ := fakeOperations(pyjson.O("remark", pyjson.O("id", int64(5)), "already", true), nil)
		output, err := g.block(A{"operation": grammar.Str(action), "thread": grammar.Int64(88), "n": grammar.Int64(5)}, nil)
		if err != nil || output.Text != expected {
			t.Errorf("%s : %q / %v", action, output.Text, err)
		}
	}
}

func TestReadingMarksResolved(t *testing.T) {
	b := block(412, 3)
	b.Set("remarks", []any{
		pyjson.O("id", int64(5), "body", "Le titre est flou.", "by", pyjson.O("handle", "emma@humain"),
			"at", "2026-10-09T18:10:00Z", "resolved_at", "2026-10-10T14:00:00Z", "resolved_by", "Emma"),
		pyjson.O("id", int64(6), "body", "Encore.", "by", pyjson.O("handle", "emma@humain"),
			"at", "2026-10-09T18:12:00Z", "resolved_at", nil),
	})
	g, _ := fakeOperations(b, nil)
	output, err := g.block(A{"operation": grammar.Str("read"), "thread": grammar.Int64(88), "n": grammar.Int64(412)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(output.Text, "(resolved)") != 1 {
		t.Errorf("une seule remarque résolue :\n%s", output.Text)
	}
	for _, line := range strings.Split(output.Text, "\n") {
		if strings.HasPrefix(line, "── remark #5") && !strings.HasSuffix(line, " (resolved)") {
			t.Errorf("en-tête : %q", line)
		}
	}
}
