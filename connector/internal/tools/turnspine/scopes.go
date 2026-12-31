package turnspine

// A scope outlives its turn while a process lives in it: only the end of the conversation stops it.

import (
	"slices"

	"odea/connector/internal/machine"
)

// Runs in the background: the end of a turn never waits for systemd.
func pruneScopes[C Conv](s Spine[C], c C) {
	s.SpineLock()
	asked := slices.Clone(c.SpineScopes())
	s.SpineUnlock()
	if len(asked) == 0 {
		return
	}
	s.SpineInBackground(func() {
		if kept := s.SpineScopeControl().Prune(asked); len(kept) < len(asked) {
			settleScopes(s, c, asked, kept)
		}
	})
}

func settleScopes[C Conv](s Spine[C], c C, asked, kept []string) {
	s.SpineLock()
	c.SetSpineScopes(machine.ForgetScopes(c.SpineScopes(), asked, kept))
	s.SpineUnlock()
	s.SpinePersist()
}

func EndScopes[C Conv](s Spine[C], c C, stop bool) string {
	if !stop {
		return ""
	}
	s.SpineLock()
	asked := slices.Clone(c.SpineScopes())
	if ev := c.SpinePersisted(); ev != nil {
		asked = machine.RememberScope(asked, ev.Scope)
	}
	s.SpineUnlock()
	if len(asked) == 0 {
		return ""
	}
	left, said := s.SpineScopeControl().End(asked)
	settleScopes(s, c, asked, left)
	if said != "" {
		s.SpineJournal("conversation %s ended%s", c.SpineKey(), said)
	}
	return said
}
