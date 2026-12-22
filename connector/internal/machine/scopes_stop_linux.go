//go:build linux

package machine

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	scopeStopStep  = 200 * time.Millisecond
	scopeStopGrace = 50 // steps between SIGTERM and SIGKILL (10 s)
	scopeKillGrace = 10 // steps after SIGKILL (2 s)
)

// SystemScopes: the scopes of the user's systemd.
func SystemScopes() Scopes {
	c := scopeControl{ctl: systemctl, sleep: time.Sleep, ownGroup: func() string {
		b, _ := os.ReadFile("/proc/self/cgroup")
		return string(b)
	}}
	return Scopes{Live: c.live, Stop: c.stop}
}

// scopeControl: what a stop asks of the system, injected so that the escalation
// is tested without systemd and without waiting.
type scopeControl struct {
	ctl      func(args ...string) (string, error)
	sleep    func(time.Duration)
	ownGroup func() string // /proc/self/cgroup
}

// liveScopeNames (pure): the scopes of a `systemctl list-units --plain
// --no-legend` output that still hold something: "deactivating" counts, a stop
// is only over once the unit is gone.
func liveScopeNames(output string) []string {
	var out []string
	for _, l := range strings.Split(output, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || !strings.HasSuffix(f[0], ".scope") || f[2] == "inactive" || f[2] == "failed" {
			continue
		}
		out = append(out, strings.TrimSuffix(f[0], ".scope"))
	}
	return out
}

func scopeUnits(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n + ".scope"
	}
	return out
}

func (c scopeControl) live(names []string) ([]string, error) {
	// A name systemd could read as a pattern or an option is not one of ours.
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		return n == "" || n != UnitName(n) || strings.HasPrefix(n, "-")
	})
	if len(names) == 0 {
		return nil, nil
	}
	output, err := c.ctl(append([]string{"list-units", "--type=scope", "--no-legend", "--plain", "--no-pager"},
		scopeUnits(names)...)...)
	if err != nil {
		return nil, fmt.Errorf("systemctl --user list-units: %w (%s)", err, output)
	}
	seen := liveScopeNames(output)
	return slices.DeleteFunc(names, func(n string) bool { return !slices.Contains(seen, n) }), nil
}

// waitGone: the names still alive after at most `steps` looks.
func (c scopeControl) waitGone(names []string, steps int) ([]string, error) {
	left, err := c.live(names)
	for i := 0; i < steps && err == nil && len(left) > 0; i++ {
		c.sleep(scopeStopStep)
		left, err = c.live(names)
	}
	return left, err
}

func (c scopeControl) stop(names []string) (stopped, left []string, err error) {
	// The connector started from a turn lives in that turn's scope: never its own.
	own := c.ownGroup()
	var ours []string
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		if n != "" && strings.Contains(own, "/"+n+".scope") {
			ours = append(ours, n)
			return true
		}
		return false
	})
	live, err := c.live(names)
	if err != nil {
		return nil, append(names, ours...), err
	}
	if len(live) == 0 {
		return nil, ours, nil
	}
	// --no-block: a scope that ignores SIGTERM would hold the command for systemd's
	// own delay (90 s by default). Its exit code says nothing more than the wait: a
	// scope that empties in the meantime is "not loaded".
	output, errStop := c.ctl(append([]string{"stop", "--no-block"}, scopeUnits(live)...)...)
	left, err = c.waitGone(live, scopeStopGrace)
	if err == nil && len(left) > 0 {
		_, _ = c.ctl(append([]string{"kill", "--signal=SIGKILL"}, scopeUnits(left)...)...)
		left, err = c.waitGone(left, scopeKillGrace)
	}
	if err != nil {
		return nil, append(live, ours...), err
	}
	if len(left) > 0 && errStop != nil {
		err = fmt.Errorf("systemctl --user stop: %w (%s)", errStop, output)
	}
	stopped = slices.DeleteFunc(slices.Clone(live), func(n string) bool { return slices.Contains(left, n) })
	return stopped, append(left, ours...), err
}
