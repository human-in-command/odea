package vibe

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// Vibe keeps its own end of a session: it goes through the scopes too, and not
// after a handoff.
func TestTerminateEndsTheScopesOfTheSession(t *testing.T) {
	t.Parallel()
	for _, stop := range []bool{true, false} {
		var asked []string
		a := &Agent{fileState: filepath.Join(t.TempDir(), "vibe.json"),
			convs: map[string]*conversation{}, byJob: map[string]*conversation{},
			scopes: machine.Scopes{
				Live: func(names []string) ([]string, error) { return names, nil },
				Stop: func(names []string) ([]string, []string, error) {
					asked = append(asked, names...)
					return names, nil, nil
				},
			}}
		done := make(chan struct{})
		close(done)
		turn := &fakeTurn{done: done}
		c := &conversation{Key: "vibe-1-1", Job: "vibe-1-1"}
		a.retain(c)
		a.memorize(c, turn, "odea-vibe-1", false, nil, "", "", time.Now())
		a.eraseTurn(c, turn)
		a.jobs.Wait()

		msg, err := a.Terminate(contract.TerminateTarget{Job: "vibe-1-1", StopLeftovers: stop})
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Equal(asked, []string{"odea-vibe-1"}); got != stop {
			t.Errorf("stop=%v: asked %v", stop, asked)
		}
		if strings.Contains(msg, "leftover processes stopped") != stop || (len(c.Scopes) == 0) != stop {
			t.Errorf("stop=%v: %q, recorded %v", stop, msg, c.Scopes)
		}
	}
}
