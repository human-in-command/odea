package gemini

import (
	"slices"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// The scopes of all the relays a session had: stopped at its end, not after a
// handoff, and never those of another session.
func TestTerminateEndsTheScopesOfItsRelays(t *testing.T) {
	for _, stop := range []bool{true, false} {
		a := trialAgent(t)
		var asked []string
		a.scopes = machine.Scopes{
			Live: func(names []string) ([]string, error) {
				return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == "odea-gemini-acp-gone" }), nil
			},
			Stop: func(names []string) ([]string, []string, error) {
				asked = append(asked, names...)
				return names, nil, nil
			},
		}
		c := &conversation{Key: "gemini-1-1", Job: "gemini-1-1"}
		other := &conversation{Key: "gemini-1-2", Job: "gemini-1-2"}
		a.retain(c)
		a.retain(other)
		a.noteRelayScope(other, &persistedACPRelay{SystemdUnit: "odea-gemini-acp-other"})
		a.noteRelayScope(c, nil) // direct pipes: no relay, no scope
		for _, unit := range []string{"odea-gemini-acp-gone", "odea-gemini-acp-1", "odea-gemini-acp-2"} {
			a.noteRelayScope(c, &persistedACPRelay{SystemdUnit: unit})
		}

		msg, err := a.Terminate(contract.TerminateTarget{Job: "gemini-1-1", StopLeftovers: stop})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"odea-gemini-acp-1", "odea-gemini-acp-2"}
		if stop && !slices.Equal(asked, want) || !stop && len(asked) != 0 {
			t.Errorf("stop=%v: asked %v", stop, asked)
		}
		if strings.Contains(msg, "leftover processes stopped") != stop || (len(c.Scopes) == 0) != stop {
			t.Errorf("stop=%v: %q, recorded %v", stop, msg, c.Scopes)
		}
		if !slices.Equal(other.Scopes, []string{"odea-gemini-acp-other"}) {
			t.Errorf("stop=%v: other session %v", stop, other.Scopes)
		}
	}
}
