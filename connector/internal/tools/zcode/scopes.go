package zcode

import (
	"slices"

	"odea/connector/internal/machine"
)

// noteEngineScope: the scope of the engine that takes the conversation enters its
// list, the emptied ones leave it. An engine inside the service has no scope.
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

// endScopes: the conversation is over, its session closed. Stops the scopes of
// the engines that held it, except those another conversation of the folder
// still uses. Returns what to add to the detail of the end.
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

// scopeUsed: does another live conversation of the folder use this scope? The one
// of the folder's current engine serves them all, even those that have not
// entered it yet. lmu held.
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
