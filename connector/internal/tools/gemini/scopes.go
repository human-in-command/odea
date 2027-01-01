package gemini

import (
	"slices"

	"odea/connector/internal/machine"
)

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
