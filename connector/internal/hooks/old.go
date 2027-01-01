package hooks

// Hooks left by the Agora v1 Python client: their command contains agora and is
// not the Go shim. Only these entries are removed; the rest of the settings file
// is kept as it is, key order included.

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"odea/connector/internal/machine"
)

// reShim: the hook shim of the Go binary, whatever its path (PATH link
// included) — never an "old" hook.
var reShim = regexp.MustCompile(`(^|[/\\\s'"])agora(\.exe)?['"]? (cale|shim) `)

func IsOldAgora(cmd string) bool {
	return strings.Contains(strings.ToLower(cmd), "agora") && !reShim.MatchString(cmd) && !IsOurs(cmd)
}

func removeIf(ev *Object, match func(string) bool) []string {
	var removedOnes []string
	for _, evt := range ev.Keys() {
		removedOnes = append(removedOnes, removeFromEvent(ev, evt, match)...)
	}
	return removedOnes
}

func removeFromEvent(ev *Object, evt string, match func(string) bool) []string {
	evNode, _ := ev.Get(evt)
	groups, ok := evNode.AsArray()
	if !ok {
		return nil // not a list: not ours, left as is
	}
	var removedOnes []string
	var guard []*Node
	touched := false
	for _, gv := range groups {
		removed, keep, changed := removeFromGroup(gv, match)
		removedOnes = append(removedOnes, removed...)
		if changed {
			touched = true
		}
		if keep {
			guard = append(guard, gv)
		}
	}
	if !touched {
		return removedOnes
	}
	if len(guard) == 0 {
		ev.Del(evt)
		return removedOnes
	}
	ev.Set(evt, ArrayNode(guard))
	return removedOnes
}

func removeFromGroup(gv *Node, match func(string) bool) ([]string, bool, bool) {
	g := gv.AsObject()
	hooksNode, _ := g.Get("hooks")
	hooksArr, hasHooks := hooksNode.AsArray()
	if g == nil || !hasHooks {
		return nil, true, false
	}
	var removedOnes []string
	var remaining []*Node
	for _, hv := range hooksArr {
		h := hv.AsObject()
		cmdNode, _ := h.Get("command")
		cmd, _ := cmdNode.AsString()
		if h != nil && match(cmd) {
			removedOnes = append(removedOnes, cmd)
			continue
		}
		remaining = append(remaining, hv)
	}
	if len(removedOnes) == 0 {
		return nil, true, false
	}
	if len(remaining) == 0 {
		return removedOnes, false, true
	}
	g.Set("hooks", ArrayNode(remaining))
	return removedOnes, true, true
}

func (f ToolFile) Old(match func(string) bool) ([]string, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil || !exists {
		return nil, err
	}
	ev, err := f.Events(r, false)
	if err != nil || ev == nil {
		return nil, err
	}
	return removeIf(ev, match), nil
}

func (f ToolFile) RemoveOld(match func(string) bool, backups string) (string, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil {
		return "", err
	}
	if !exists {
		return fmt.Sprintf("hooks %s: nothing to remove (%s missing)", f.Name, f.Path), nil
	}
	ev, err := f.Events(r, false)
	if err != nil {
		return "", fmt.Errorf("%s: %v; nothing written", f.Path, err)
	}
	var removedOnes []string
	if ev != nil {
		removedOnes = removeIf(ev, match)
	}
	if len(removedOnes) == 0 {
		return fmt.Sprintf("hooks %s: nothing to remove (%s)", f.Name, f.Path), nil
	}
	saved, err := machine.Backup(f.Path, backups)
	if err != nil {
		return "", fmt.Errorf("cannot back up %s (%v): nothing written", f.Path, err)
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(f.Path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := machine.WriteAtomic(f.Path, []byte(r.Dumps(2)+"\n"), mode); err != nil {
		return "", err
	}
	return fmt.Sprintf("hooks %s: %d entry(ies) from previous installation removed from %s, backup %s",
		f.Name, len(removedOnes), f.Path, saved), nil
}
