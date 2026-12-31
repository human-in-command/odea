package zcode

import (
	"slices"

	"odea/connector/internal/machine"
)

// An engine inside the service has no scope.
func (z *ZCode) noteEngineScope(r *launchedConversation, mt *heldEngine) {
	if !mt.detached {
		return
	}
	ev := z.readEngines()[r.Folder]
	if ev == nil || ev.SystemdUnit == "" {
		return
	}
	z.lmu.Lock()
	asked := slices.Clone(r.Scopes)
	z.lmu.Unlock()
	if slices.Contains(asked, ev.SystemdUnit) {
		return
	}
	kept := z.holding.scopes.Prune(asked)
	z.lmu.Lock()
	r.Scopes = machine.RememberScope(machine.ForgetScopes(r.Scopes, asked, kept), ev.SystemdUnit)
	z.persist()
	z.lmu.Unlock()
}

func (z *ZCode) endScopes(r *launchedConversation) string {
	current := ""
	if ev := z.readEngines()[r.Folder]; ev != nil {
		current = ev.SystemdUnit
	}
	z.lmu.Lock()
	var asked []string
	for _, name := range r.Scopes {
		if !z.scopeUsed(r, name, current) {
			asked = append(asked, name)
		}
	}
	z.lmu.Unlock()
	if len(asked) == 0 {
		return ""
	}
	left, said := z.holding.scopes.End(asked)
	z.lmu.Lock()
	r.Scopes = machine.ForgetScopes(r.Scopes, asked, left)
	z.persist()
	z.lmu.Unlock()
	if said != "" {
		z.journal("conversation %s%s", r.Key, said)
	}
	return said
}

// Called with lmu held. The folder's current engine serves all its conversations,
// even those not yet in it.
func (z *ZCode) scopeUsed(ended *launchedConversation, name, current string) bool {
	for _, r := range z.launchedList {
		if r == nil || r == ended || r.Terminated || r.Abandoned || r.Folder != ended.Folder {
			continue
		}
		if name == current || slices.Contains(r.Scopes, name) {
			return true
		}
	}
	return false
}
