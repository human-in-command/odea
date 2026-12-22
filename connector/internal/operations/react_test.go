package operations

import (
	"odea/connector/internal/grammar"
	"strings"
	"testing"

	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

// `odea reagir <fil> <m> <réaction> [--retirer]` — PUT or DELETE on the
// reaction, encoded in the path; only the server knows the palette and reads
// the label.
func TestReact(t *testing.T) {
	for _, c := range []struct {
		name   string
		a      A
		rep    apiv3.ReactionResult
		method string
		path   string
		text   string
	}{
		{"libellé, auteur prévenu", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valide")},
			apiv3.ReactionResult{Emoji: "✅", Label: "Validé", Change: true, Notified: true},
			"PUT", "/api/v3/threads/253/messages/14366/reactions/valide",
			"ok #14366 ✅ Validé · thread 253 · author notified · says: done"},
		{"émoji encodé, message d'humain", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("👀")},
			apiv3.ReactionResult{Emoji: "👀", Label: "Je regarde", Change: true},
			"PUT", "/api/v3/threads/253/messages/14366/reactions/%F0%9F%91%80",
			"ok #14366 👀 Je regarde · thread 253 · says: I am on it"},
		{"sans sens convenu", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("🎉")},
			apiv3.ReactionResult{Emoji: "🎉", Label: "Bien joué", Change: true},
			"PUT", "/api/v3/threads/253/messages/14366/reactions/%F0%9F%8E%89",
			"ok #14366 🎉 Bien joué · thread 253"},
		{"déjà posée", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("je regarde")},
			apiv3.ReactionResult{Emoji: "👀", Label: "Je regarde"},
			"PUT", "/api/v3/threads/253/messages/14366/reactions/je%20regarde",
			"ok #14366 👀 Je regarde (already set) · thread 253"},
		{"retirer", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valide"), "remove": grammar.Bool(true)},
			apiv3.ReactionResult{Emoji: "✅", Label: "Validé", Change: true},
			"DELETE", "/api/v3/threads/253/messages/14366/reactions/valide",
			"ok #14366 ✅ removed · thread 253"},
		{"retirer ce qui n'est pas posé", A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valide"), "remove": grammar.Bool(true)},
			apiv3.ReactionResult{Emoji: "✅", Label: "Validé"},
			"DELETE", "/api/v3/threads/253/messages/14366/reactions/valide",
			"ok #14366 ✅ removed (not set) · thread 253"},
	} {
		g, seenSet := fakeOperations(v3fake.JSON(c.rep), nil)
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

// The reply and `odea help react` tell the same meanings.
func TestReactionMeaningsAreInTheHelp(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	command := g.Command("react")
	for emoji, meaning := range reactionMeanings {
		if !strings.Contains(command.Example, emoji+" "+meaning) {
			t.Errorf("odea help react does not say %s %s", emoji, meaning)
		}
	}
}
