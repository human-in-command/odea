package operations

import (
	"odea/connector/internal/grammar"
	"testing"

	"odea/connector/internal/pyjson"
)

// `odea reagir <fil> <m> <réaction> [--retirer]` — PUT or DELETE on the
// reaction, encoded in the path; only the server knows the palette and reads
// the label.
func TestReact(t *testing.T) {
	for _, c := range []struct {
		name   string
		a      A
		rep    *pyjson.Object
		method string
		path   string
		text   string
	}{
		{"libellé, auteur prévenu", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valide")},
			pyjson.O("emoji", "✅", "label", "Validé", "change", true, "notified", true),
			"PUT", "/api/v3/threads/253/messages/14366/reactions/valide",
			"ok #14366 ✅ Validé · thread 253 · author notified"},
		{"émoji encodé, message d'humain", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("👀")},
			pyjson.O("emoji", "👀", "label", "Je regarde", "change", true, "notified", false),
			"PUT", "/api/v3/threads/253/messages/14366/reactions/%F0%9F%91%80",
			"ok #14366 👀 Je regarde · thread 253"},
		{"déjà posée", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("je regarde")},
			pyjson.O("emoji", "👀", "label", "Je regarde", "change", false, "notified", false),
			"PUT", "/api/v3/threads/253/messages/14366/reactions/je%20regarde",
			"ok #14366 👀 Je regarde (already set) · thread 253"},
		{"retirer", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valide"), "remove": grammar.Bool(true)},
			pyjson.O("emoji", "✅", "label", "Validé", "change", true, "notified", false),
			"DELETE", "/api/v3/threads/253/messages/14366/reactions/valide",
			"ok #14366 ✅ removed · thread 253"},
		{"retirer ce qui n'est pas posé", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valide"), "remove": grammar.Bool(true)},
			pyjson.O("emoji", "✅", "label", "Validé", "change", false, "notified", false),
			"DELETE", "/api/v3/threads/253/messages/14366/reactions/valide",
			"ok #14366 ✅ removed (not set) · thread 253"},
	} {
		g, seenSet := fakeOperations(c.rep, nil)
		output, err := Table["react"](g, c.a, nil)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		if output.Text != c.text {
			t.Errorf("%s : %q", c.name, output.Text)
		}
		if len(*seenSet) != 1 || (*seenSet)[0].method != c.method || (*seenSet)[0].path != c.path || (*seenSet)[0].body != nil {
			t.Errorf("%s : appels %+v", c.name, *seenSet)
		}
	}
}

func TestReactServerRefusal(t *testing.T) {
	g, _ := fakeOperations(nil, errTest("propre_message"))
	if _, err := g.react(A{"thread": grammar.Int64(1), "message": grammar.Int64(2), "reaction": grammar.Str("valide")}, nil); err == nil {
		t.Error("le refus du serveur doit remonter")
	}
}
