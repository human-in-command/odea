package connector

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

// ownerlessScopes: the machine's scopes no living session of any tool owns.
// nil without a listing (ScopeList unset). The holdings are read after the
// listing, so that a turn starting in between is not reported.
func (c *Connector) ownerlessScopes() *apiv3.MachineScopes {
	if c.ScopeList == nil {
		return nil
	}
	scopes, state := c.ScopeList()
	out := &apiv3.MachineScopes{State: state, Items: []apiv3.OwnerlessScope{}}
	if state != apiv3.ScopesStateOK {
		return out
	}
	var held machine.ScopeHolders
	for _, t := range c.Tools {
		if h, ok := t.(contract.HoldsScopes); ok {
			names, pids := h.HeldScopes()
			held.Names = append(held.Names, names...)
			held.PIDs = append(held.PIDs, pids...)
		}
		if s, ok := t.(contract.RunsSharedService); ok {
			held.Shared = append(held.Shared, s.IsSharedService)
		}
	}
	out.Items = machine.OwnerlessScopes(scopes, held)
	return out
}

// journalLeftovers: one line the first time a leftover scope is declared.
func (c *Connector) journalLeftovers(s *apiv3.MachineScopes) {
	if s == nil || s.State != apiv3.ScopesStateOK {
		return
	}
	seen := map[string]bool{}
	var fresh []apiv3.OwnerlessScope
	c.mu.Lock()
	for _, item := range s.Items {
		if item.Kind != apiv3.ScopeKindLeftover {
			continue
		}
		seen[item.Name] = true
		if !c.reportedScopes[item.Name] {
			fresh = append(fresh, item)
		}
	}
	c.reportedScopes = seen
	c.mu.Unlock()
	for _, item := range fresh {
		c.Journal("scope " + item.Name + " has no living session (" + item.MainProcess + ") — nothing is stopped")
	}
}
