package gemini

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

var _ contract.HoldsScopes = (*Agent)(nil)

// HeldScopes: contract.HoldsScopes — the turns and the relays held for the
// conversations not terminated.
func (a *Agent) HeldScopes() (names []string, pids []int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range a.convs {
		if c.Terminated {
			continue
		}
		names = append(names, c.Scopes...)
		if rel := c.ACPRelay; rel != nil {
			if rel.SystemdUnit != "" {
				names = append(names, machine.UnitName(rel.SystemdUnit))
			}
			pids = append(pids, rel.PID, rel.EnginePID)
		}
	}
	return names, pids
}
