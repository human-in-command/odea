package machine

// The systemd scopes a session recorded as its own: which ones still hold a
// process, and how to stop them. Only recorded names go through here, never a
// prefix: a scope nobody recorded may hold a service shared by other sessions.

import (
	"fmt"
	"slices"
	"strings"
)

// Scopes: the two gestures on recorded scopes, replaceable by tests. The zero
// value does nothing and forgets nothing.
type Scopes struct {
	// Live: those of `names` that still hold a process. An error means "unknown",
	// never "empty".
	Live func(names []string) ([]string, error)
	// Stop: SIGTERM, a delay, then SIGKILL. A name that no longer exists is not an
	// error. `stopped` and `left` only hold names that were alive.
	Stop func(names []string) (stopped, left []string, err error)
}

// Prune: `names` without the scopes known to be gone.
func (s Scopes) Prune(names []string) []string {
	if s.Live == nil || len(names) == 0 {
		return names
	}
	live, err := s.Live(names)
	if err != nil {
		return names
	}
	var out []string
	for _, n := range names {
		if slices.Contains(live, n) {
			out = append(out, n)
		}
	}
	return out
}

// End: stops the recorded scopes. Returns those still to remember, and what to
// add to the detail of the end ("" when there was nothing to stop).
func (s Scopes) End(names []string) (left []string, said string) {
	if s.Stop == nil || len(names) == 0 {
		return names, ""
	}
	stopped, left, err := s.Stop(names)
	if len(stopped) > 0 {
		said = fmt.Sprintf("; leftover processes stopped (%s)", strings.Join(stopped, ", "))
	}
	if err != nil {
		said += fmt.Sprintf("; leftover processes not stopped: %v", err)
	} else if len(left) > 0 {
		said += fmt.Sprintf("; leftover processes still alive (%s)", strings.Join(left, ", "))
	}
	return left, said
}

// RememberScope: `names` with `name` once ("" adds nothing).
func RememberScope(names []string, name string) []string {
	if name == "" || slices.Contains(names, name) {
		return names
	}
	return append(slices.Clone(names), name)
}

// ForgetScopes: `names` without those of `asked` that are not in `kept` — what
// was recorded since `asked` was read stays.
func ForgetScopes(names, asked, kept []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(asked, n) || slices.Contains(kept, n) {
			out = append(out, n)
		}
	}
	return out
}
