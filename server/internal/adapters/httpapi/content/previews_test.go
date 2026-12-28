package content

import (
	"strings"
	"testing"
	"unicode/utf8"

	"odea/server/internal/domain"
)

func TestBuildDeckExcerptLeavesCodeBlocksOut(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"a diagram then a sentence": {"```mermaid\nflowchart LR\n  A --> B\n```\nThe order flow.", "The order flow."},
		"a tilde fence":             {"Before.\n~~~go\nx := 1\n~~~\nAfter.", "Before. After."},
		"a fence never closed":      {"Before.\n```\nx := 1\n\ny := 2", "Before."},
		"a shorter run inside":      {"````md\n```\ncode\n```\n````\nAfter.", "After."},
		"another marker inside":     {"~~~\n```\ncode\n~~~\nAfter.", "After."},
		"a quoted fence":            {"> ```\n> code\n> ```\n> Quoted.", "Quoted."},
		"inline code":               {"Run `odea help` first.", "Run odea help first."},
		"inline triple backticks":   {"```odea help``` lists them.", "odea help lists them."},
	} {
		t.Run(name, func(t *testing.T) {
			if got := BuildDeckExcerpt(tc.content); got != tc.want {
				t.Errorf("BuildDeckExcerpt(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}

func TestDeckPreviewTakesTheExcerptAfterADiagram(t *testing.T) {
	diagram, sentence := "```mermaid\nflowchart LR\n  A --> B\n```", "The order flow."
	blocks := []domain.Block{{Type: "text", Content: &diagram}, {Type: "text", Content: &sentence}}
	if got := DeckPreviewOf(blocks).Excerpt; got != sentence {
		t.Errorf("excerpt = %q, want %q", got, sentence)
	}
	if got := DeckPreviewOf(blocks[:1]).Excerpt; got != "" {
		t.Errorf("excerpt of a diagram alone = %q, want none", got)
	}
}

func TestBuildDeckExcerptSeparatesAHeadingFromWhatFollows(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"a heading then a paragraph": {"## Print run\nPaper for the six titles.", "Print run · Paper for the six titles."},
		"two headings in a row":      {"# Print run\n## Paper\nSix titles.", "Print run · Paper · Six titles."},
		"a heading ending with ?":    {"## Why?\nBecause.", "Why? Because."},
		"a heading ending with .":    {"## Done.\nNext step.", "Done. Next step."},
		"a heading alone":            {"## Print run", "Print run"},
		"a paragraph on two lines":   {"First line\nsecond line.", "First line second line."},
		"a heading then a table row": {"## Costs\n| Paper | 4 |", "Costs · Paper · 4"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := BuildDeckExcerpt(tc.content); got != tc.want {
				t.Errorf("BuildDeckExcerpt(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}

func TestBuildDeckExcerptKeepsTheLengthLimitWithASeparator(t *testing.T) {
	heading := "## " + strings.Repeat("a", DeckPreviewMaxRunes-3)
	got := BuildDeckExcerpt(heading + "\nafter")
	if n := utf8.RuneCountInString(got); n > DeckPreviewMaxRunes {
		t.Errorf("excerpt has %d runes, want at most %d", n, DeckPreviewMaxRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("excerpt = %q, want it truncated with an ellipsis", got)
	}
}
