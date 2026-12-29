package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestDocPartArchiveRestoreSaysTheNextVersionWarning(t *testing.T) {
	for _, act := range []string{"archive", "restore"} {
		done := map[string]string{"archive": "archived", "restore": "restored"}[act]
		for _, c := range []struct {
			name     string
			warnings []apiv3.DeckWarning
		}{
			{"with the warning", nextVersionWarning()},
			{"without it", nil},
		} {
			t.Run(act+" "+c.name, func(t *testing.T) {
				edited := apiv3.BlockEditedResponse{BlockResponse: v3fake.Block(412, 4), Warnings: c.warnings}
				g := &Operations{call: v3fake.Call(nil, func(method, path string, body any) (any, error) {
					if method == "POST" {
						return edited, nil
					}
					return v3fake.DeckDetail(v3fake.Deck(10, "Plan de recette"), v3fake.Block(412, 3)), nil
				})}
				g.raw = rawOf(g.call)
				out, err := g.docStateAction(act, []string{"88", "10.2"})
				if err != nil {
					t.Fatal(err)
				}
				first := "ok doc #10.2 " + done + " (v4) · thread 88"
				if !strings.HasPrefix(out.Text, first) {
					t.Errorf("first line: %q", out.Text)
				}
				hasWarning := strings.Contains(out.Text, nextVersionLine)
				if hasWarning != (c.warnings != nil) {
					t.Errorf("warning expected %v: %q", c.warnings != nil, out.Text)
				}
			})
		}
	}
}
