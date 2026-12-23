package domain

import (
	"strings"
	"testing"
)

// A refused label is answered with the closest known one — the help of
// `odea react` lists the palette labels, and the suggestion lets the caller
// correct itself in one step (#1815).
func TestClosestReactionLabel(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ raw, want string }{
		{"aproved", "approved"},
		{"Agree", "agreed"},
		{"valide!", "valide"},
		{"merci beaucoup", "merci"},
		{"warnng", "warning"},
		{"bravoo", "bravo"},
	} {
		if got := ClosestReactionLabel(c.raw); got != c.want {
			t.Errorf("ClosestReactionLabel(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
	if got := ClosestReactionLabel("  "); got != "" {
		t.Errorf("ClosestReactionLabel of spaces = %q, want none", got)
	}
}

// The refusal of an unknown reaction names the closest known label.
func TestValidateEmojiSuggestsTheClosestLabel(t *testing.T) {
	t.Parallel()
	_, refusal := ValidateEmoji("aproved")
	if refusal == nil {
		t.Fatal("aproved accepted as a reaction")
	}
	if !strings.Contains(refusal.WhatToDo, `"approved"`) {
		t.Errorf("refusal does not suggest the closest label: %s", refusal.WhatToDo)
	}
}
