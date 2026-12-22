//go:build linux

package machine

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeSystemd: scopes and how each one ends — "polite" on stop, "stubborn" only
// on SIGKILL, "stuck" never.
type fakeSystemd struct {
	scopes map[string]string
	calls  []string
	broken bool
}

func (f *fakeSystemd) ctl(args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if f.broken {
		return "Failed to connect to bus", errors.New("exit status 1")
	}
	var lines []string
	for unit, kind := range f.scopes {
		if !slices.Contains(args, unit+".scope") {
			continue
		}
		switch {
		case args[0] == "list-units":
			lines = append(lines, unit+".scope loaded active running "+unit)
		case args[0] == "stop" && kind == "polite", args[0] == "kill" && kind == "stubborn":
			delete(f.scopes, unit)
		}
	}
	return strings.Join(lines, "\n"), nil
}

func (f *fakeSystemd) called(verb string) bool {
	return slices.ContainsFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, verb) })
}

func (f *fakeSystemd) control(own string) scopeControl {
	return scopeControl{ctl: f.ctl, sleep: func(time.Duration) {}, ownGroup: func() string { return own }}
}

func TestStopScopes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		kind          string // "": the scope no longer exists
		stopped, left []string
		stop, kill    bool
	}{
		{name: "polite", kind: "polite", stopped: []string{"odea-x-1"}, stop: true},
		{name: "ignores SIGTERM", kind: "stubborn", stopped: []string{"odea-x-1"}, stop: true, kill: true},
		{name: "survives SIGKILL", kind: "stuck", left: []string{"odea-x-1"}, stop: true, kill: true},
		{name: "already gone"},
	}
	for _, c := range cases {
		f := &fakeSystemd{scopes: map[string]string{"odea-other-1": "polite"}}
		if c.kind != "" {
			f.scopes["odea-x-1"] = c.kind
		}
		stopped, left, err := f.control("").stop([]string{"odea-x-1"})
		if err != nil || !slices.Equal(stopped, c.stopped) || !slices.Equal(left, c.left) {
			t.Errorf("%s: stopped %v, left %v, %v", c.name, stopped, left, err)
		}
		if f.called("stop") != c.stop || f.called("kill") != c.kill {
			t.Errorf("%s: calls %q", c.name, f.calls)
		}
		if f.scopes["odea-other-1"] == "" {
			t.Errorf("%s: a scope nobody asked for was stopped", c.name)
		}
	}
}

func TestStopScopesUnreadableForgetsNothing(t *testing.T) {
	t.Parallel()
	f := &fakeSystemd{broken: true}
	stopped, left, err := f.control("").stop([]string{"odea-x-1"})
	if err == nil || len(stopped) != 0 || !reflect.DeepEqual(left, []string{"odea-x-1"}) || f.called("stop") {
		t.Fatalf("stopped %v, left %v, %v, calls %q", stopped, left, err, f.calls)
	}
}

// Refusals: the connector's own scope, and names systemd would read as a pattern
// or an option.
func TestStopScopesRefusals(t *testing.T) {
	t.Parallel()
	f := &fakeSystemd{scopes: map[string]string{"odea-x-1": "polite"}}
	own := "0::/user.slice/user-1000.slice/user@1000.service/app.slice/odea-x-1.scope\n"
	stopped, left, err := f.control(own).stop([]string{"odea-x-1", "odea-*", "--all", ""})
	if err != nil || len(stopped) != 0 || !reflect.DeepEqual(left, []string{"odea-x-1"}) || len(f.calls) != 0 {
		t.Fatalf("stopped %v, left %v, %v, calls %q", stopped, left, err, f.calls)
	}
}

func TestLiveScopeNames(t *testing.T) {
	t.Parallel()
	output := "odea-a-1.scope loaded active running x\n" +
		"odea-b-1.scope loaded deactivating stop-sigterm x\n" +
		"odea-c-1.scope loaded failed failed x\n" +
		"odea-d-1.service loaded active running x\n\n"
	if got := liveScopeNames(output); !reflect.DeepEqual(got, []string{"odea-a-1", "odea-b-1"}) {
		t.Fatalf("live: %v", got)
	}
}
