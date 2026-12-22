package shim

import "testing"

func TestKeepsBackslash(t *testing.T) {
	cases := []struct {
		name        string
		escapedFrom rune
		next        rune
		keeps       bool
	}{
		{"outside quotes", stateWord, 'n', false},
		{"ordinary character in double quotes", '"', 'n', true},
		{"the quote itself", '"', '"', false},
		{"a second backslash", '"', '\\', false},
	}
	for _, c := range cases {
		if got := keepsBackslash(c.escapedFrom, c.next); got != c.keeps {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
