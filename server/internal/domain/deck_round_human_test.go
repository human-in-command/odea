package domain

import "testing"

// #138: while a later round is a draft, a human reads the last delivered round.
func TestDeckRoundForHuman(t *testing.T) {
	cases := []struct {
		state     string
		round     int
		requested int
		want      int
	}{
		{"draft", 3, 0, 2},
		{"draft", 3, 3, 2},
		{"draft", 3, 1, 1},
		{"draft", 1, 0, 0},
		{"ready", 3, 0, 0},
		{"reviewed", 3, 2, 2},
	}
	for _, c := range cases {
		if got := DeckRoundForHuman(c.state, c.round, c.requested); got != c.want {
			t.Errorf("DeckRoundForHuman(%q, %d, %d) = %d, want %d", c.state, c.round, c.requested, got, c.want)
		}
	}
}
