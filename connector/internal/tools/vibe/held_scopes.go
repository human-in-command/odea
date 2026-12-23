package vibe

import "odea/connector/internal/contract"

var _ contract.HoldsScopes = (*Agent)(nil)

// HeldScopes: contract.HoldsScopes.
func (a *Agent) HeldScopes() (names []string, pids []int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range a.convs {
		if c.Terminated {
			continue
		}
		names = append(names, c.Scopes...)
		if ev := c.Persisted; ev != nil {
			names = append(names, ev.Scope)
			pids = append(pids, ev.PID)
		}
	}
	return names, pids
}
