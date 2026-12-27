package content

import (
	"testing"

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
