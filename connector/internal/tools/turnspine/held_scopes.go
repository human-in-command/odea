package turnspine

import "odea/connector/internal/contract"

var _ contract.HoldsScopes = (*Core[BaseConv])(nil)

// HeldScopes: contract.HoldsScopes — the scopes and turn processes of the
// conversations not terminated.
func (c *Core[C]) HeldScopes() (names []string, pids []int) {
	c.Mu.Lock()
	defer c.Mu.Unlock()
	for _, conv := range c.SpineConvs() {
		if conv.SpineTerminated() {
			continue
		}
		names = append(names, conv.SpineScopes()...)
		if ev := conv.SpinePersisted(); ev != nil {
			names = append(names, ev.Scope)
			pids = append(pids, ev.PID)
		}
	}
	return names, pids
}
