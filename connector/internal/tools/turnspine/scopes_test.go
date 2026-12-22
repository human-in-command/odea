package turnspine

import (
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// fakeScopes: the scopes that still hold a process, and those asked to stop.
type fakeScopes struct {
	mu    sync.Mutex
	alive []string
	asked []string
	err   error
}

func (f *fakeScopes) control() machine.Scopes {
	live := func(names []string) []string {
		var out []string
		for _, n := range names {
			if slices.Contains(f.alive, n) {
				out = append(out, n)
			}
		}
		return out
	}
	return machine.Scopes{
		Live: func(names []string) ([]string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return live(names), f.err
		},
		Stop: func(names []string) ([]string, []string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.asked = append(f.asked, names...)
			if f.err != nil {
				return nil, names, f.err
			}
			stopped := live(names)
			f.alive = slices.DeleteFunc(f.alive, func(n string) bool { return slices.Contains(stopped, n) })
			return stopped, nil, nil
		},
	}
}

func scopeCore(t *testing.T, f *fakeScopes) *Core[*recConv] {
	t.Helper()
	core := NewCore[*recConv]("toolx", nil, nil, nil)
	core.KeyRe = regexp.MustCompile(`^k\d+$`)
	core.FileState = filepath.Join(t.TempDir(), "state.json")
	core.Scopes = f.control()
	core.CollectFacts = func(*recConv, string, string) Facts { return Facts{Settled: true, Text: "ok"} }
	core.Resumable = func(*recConv) bool { return false }
	return &core
}

// finishedTurn: a conversation whose turn is over, started in `scope`.
func finishedTurn(core *Core[*recConv], key, scope string) *recConv {
	cv := &recConv{Record: Record{Key: key, Job: key}}
	Retain(core, cv)
	t := &fpTurn{pid: 4242, out: ""}
	Memorize(core, cv, t, scope, false, nil, "", "", time.Now())
	EraseTurn(core, cv, t)
	core.Jobs.Wait()
	return cv
}

func TestTerminateStopsWhatAFinishedTurnLeft(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		alive  bool // the scope still holds a process
		stop   bool // nobody takes over (false: a handoff)
		asked  int
		detail string
	}{
		{name: "ended", alive: true, stop: true, asked: 1, detail: "leftover processes stopped (odea-toolx-k1-1)"},
		{name: "handoff", alive: true, stop: false},
		{name: "nothing left", alive: false, stop: true},
	}
	for _, c := range cases {
		f := &fakeScopes{}
		if c.alive {
			f.alive = []string{"odea-toolx-k1-1"}
		}
		core := scopeCore(t, f)
		cv := finishedTurn(core, "k1", "odea-toolx-k1-1")
		if got := len(cv.SpineScopes()) == 1; got != c.alive {
			t.Fatalf("%s: recorded after the turn: %v", c.name, cv.SpineScopes())
		}
		msg, err := Terminate(core, contract.TerminateTarget{Job: "k1", StopLeftovers: c.stop})
		core.Jobs.Wait()
		if err != nil || len(f.asked) != c.asked || !strings.Contains(msg, c.detail) {
			t.Errorf("%s: %q, %v, asked to stop %v", c.name, msg, err, f.asked)
		}
		// after a handoff the scope stays alive and stays recorded
		if kept := c.alive && !c.stop; (len(f.alive) == 1) != kept || (len(cv.SpineScopes()) == 1) != kept {
			t.Errorf("%s: alive %v, recorded %v", c.name, f.alive, cv.SpineScopes())
		}
	}
}

func TestTerminateLeavesTheOtherSession(t *testing.T) {
	t.Parallel()
	f := &fakeScopes{alive: []string{"odea-toolx-k1-1", "odea-toolx-k2-1"}}
	core := scopeCore(t, f)
	finishedTurn(core, "k1", "odea-toolx-k1-1")
	other := finishedTurn(core, "k2", "odea-toolx-k2-1")
	if _, err := Terminate(core, contract.TerminateTarget{Job: "k1", StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.asked, []string{"odea-toolx-k1-1"}) || !slices.Equal(f.alive, []string{"odea-toolx-k2-1"}) ||
		!slices.Equal(other.SpineScopes(), []string{"odea-toolx-k2-1"}) {
		t.Fatalf("asked %v, alive %v, other %v", f.asked, f.alive, other.SpineScopes())
	}
}

// The list is on disk: a restarted connector still stops what an earlier turn
// left. A scope recorded between two turns is not lost to a later one either.
func TestScopesSurviveARestart(t *testing.T) {
	t.Parallel()
	f := &fakeScopes{alive: []string{"odea-toolx-k1-1"}}
	core := scopeCore(t, f)
	cv := finishedTurn(core, "k1", "odea-toolx-k1-1")
	next := &fpTurn{pid: 4243}
	Memorize(core, cv, next, "odea-toolx-k1-2", false, nil, "", "", time.Now()) // the connector dies during this turn

	again := scopeCore(t, f)
	again.FileState = core.FileState
	Load(again)
	if _, err := Terminate(again, contract.TerminateTarget{Job: "k1", StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	again.Jobs.Wait()
	if len(f.alive) != 0 || !slices.Contains(f.asked, "odea-toolx-k1-1") {
		t.Fatalf("asked %v, alive %v", f.asked, f.alive)
	}
}

// systemd does not answer: the end succeeds, says so, and forgets nothing.
func TestTerminateWithSystemdSilent(t *testing.T) {
	t.Parallel()
	f := &fakeScopes{err: errors.New("no bus")}
	core := scopeCore(t, f)
	cv := finishedTurn(core, "k1", "odea-toolx-k1-1")
	msg, err := Terminate(core, contract.TerminateTarget{Job: "k1", StopLeftovers: true})
	core.Jobs.Wait()
	if err != nil || !strings.Contains(msg, "not stopped: no bus") || len(cv.SpineScopes()) != 1 {
		t.Fatalf("%q, %v, recorded %v", msg, err, cv.SpineScopes())
	}
}

// Without systemd a turn has no scope: nothing recorded, nothing asked.
func TestTurnWithoutScopeRecordsNothing(t *testing.T) {
	t.Parallel()
	f := &fakeScopes{}
	core := scopeCore(t, f)
	core.OffService = func(cmd []string, _ string) []string { return cmd }
	core.LaunchFile = nil
	core.Start = func([]string, string, []string) (Turn, error) { return &fpTurn{pid: 4242}, nil }
	core.Wrap = func(argv []string, _ *[]string) []string { return argv }
	_, scope, err := LaunchProcess(core, []string{"/bin/tool"}, "", nil, "odea-toolx-k1-1")
	if err != nil || scope != "" {
		t.Fatalf("scope %q, %v", scope, err)
	}
	cv := finishedTurn(core, "k1", scope)
	if _, err := Terminate(core, contract.TerminateTarget{Job: "k1", StopLeftovers: true}); err != nil {
		t.Fatal(err)
	}
	if len(cv.SpineScopes()) != 0 || len(f.asked) != 0 {
		t.Fatalf("recorded %v, asked %v", cv.SpineScopes(), f.asked)
	}
}
