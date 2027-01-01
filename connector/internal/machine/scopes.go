package machine

// Only recorded scope names go through here, never a prefix: a scope nobody recorded may hold a service shared by other sessions.

import (
	"fmt"
	"slices"
	"strings"
)

type Scopes struct {
	// An error means "unknown", never "empty": a failed read must not read as no scope alive.
	Live func(names []string) ([]string, error)
	Stop func(names []string) (stopped, left []string, err error)
}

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

func RememberScope(names []string, name string) []string {
	if name == "" || slices.Contains(names, name) {
		return names
	}
	return append(slices.Clone(names), name)
}

// Names recorded after `asked` was read stay: a scope started meanwhile is not forgotten.
func ForgetScopes(names, asked, kept []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(asked, n) || slices.Contains(kept, n) {
			out = append(out, n)
		}
	}
	return out
}
