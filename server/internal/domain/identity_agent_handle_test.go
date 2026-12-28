package domain

import "testing"

func TestFormatAgentHandle(t *testing.T) {
	cases := []struct {
		name, machine string
		human         bool
		want          string
	}{
		{"Ada", "laptop", true, "Ada@odea"},
		{"Ada", "laptop", false, "Ada@laptop"},
		{"Ada", "", false, "Ada"},
		{"", "laptop", false, ""},
		{"", "", true, ""},
	}
	for _, c := range cases {
		if got := FormatAgentHandle(c.name, c.machine, c.human); got != c.want {
			t.Errorf("FormatAgentHandle(%q, %q, %v) = %q, want %q", c.name, c.machine, c.human, got, c.want)
		}
	}
}

func TestFormatViewedAgentHandle(t *testing.T) {
	cases := []struct {
		name, machine string
		human, hidden bool
		want          string
	}{
		{"builder", "laptop", false, false, "builder@laptop"},
		{"builder", "laptop", false, true, "builder"},
		{"Ada", "laptop", true, true, "Ada@odea"},
		{"", "", false, true, ""},
	}
	for _, c := range cases {
		if got := FormatViewedAgentHandle(c.name, c.machine, c.human, c.hidden); got != c.want {
			t.Errorf("FormatViewedAgentHandle(%q, %q, %v, %v) = %q, want %q", c.name, c.machine, c.human, c.hidden, got, c.want)
		}
	}
}
