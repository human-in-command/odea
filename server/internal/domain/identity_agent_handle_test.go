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

func TestActorIsHuman(t *testing.T) {
	cases := []struct {
		name  string
		actor Actor
		want  bool
	}{
		{"operator", Actor{Kind: ActorOperator, UserID: 1, UserLogin: "owner"}, true},
		{"human agent type", Actor{Kind: ActorSession, AgentID: 2, AgentType: "human"}, true},
		{"session tool", Actor{Kind: ActorSession, AgentID: 3, SessionID: 30, AgentType: "gemini"}, false},
		{"session empty type", Actor{Kind: ActorSession, AgentID: 4, SessionID: 40}, false},
		{"machine", Actor{Kind: ActorMachine, MachineID: 5}, false},
		{"anonymous", Actor{Kind: ActorAnonymous}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.actor.IsHuman(); got != tc.want {
				t.Fatalf("Actor.IsHuman() = %v, want %v", got, tc.want)
			}
		})
	}
}
