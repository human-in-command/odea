package gemini

import (
	"slices"

	"odea/connector/internal/machine"
)

// noteRelayScope: the scope of a relay enters the list of its conversation, the
// emptied ones leave it.
func (a *Agent) noteRelayScope(c *conversation, rel *persistedACPRelay) {
	if rel == nil || rel.SystemdUnit == "" {
		return
	}
	a.mu.Lock()
	asked := slices.Clone(c.Scopes)
	a.mu.Unlock()
	kept := a.scopes.Prune(asked)
	a.mu.Lock()
	c.Scopes = machine.RememberScope(machine.ForgetScopes(c.Scopes, asked, kept), machine.UnitName(rel.SystemdUnit))
	a.mu.Unlock()
	a.persist()
}

// endScopes: the conversation is over and its relay cut. `stop`: nobody takes
// over, what is left in the scopes of its relays is stopped. Returns what to add
// to the detail of the end.
func (a *Agent) endScopes(c *conversation, stop bool) string {
	if !stop {
		return ""
	}
	a.mu.Lock()
	asked := slices.Clone(c.Scopes)
	a.mu.Unlock()
	if len(asked) == 0 {
		return ""
	}
	left, said := a.scopes.End(asked)
	a.mu.Lock()
	c.Scopes = machine.ForgetScopes(c.Scopes, asked, left)
	a.mu.Unlock()
	a.persist()
	if said != "" {
		a.journal("conversation %s ended%s", c.Key, said)
	}
	return said
}
