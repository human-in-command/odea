package hooks

// The hooks of an earlier installation of Agora (Python client, v1:
// `~/.local/share/agora/agora-hook`, relay `agora-relay.py`…), left in a
// tool's settings after a re-enrollment. They are recognized one by one: the
// command contains "agora" and is not the hook shim of the Go binary. The
// removal only touches these entries: the rest of the file (other hooks,
// other settings, key order) is rewritten as is.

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

// IsOldAgora: the command of a hook from an earlier installation of
// Agora (contains "agora", without being the hook shim of the Go binary).
func IsOldAgora(cmd string) bool {
	return strings.Contains(strings.ToLower(cmd), "agora") && !reShim.MatchString(cmd) && !IsOurs(cmd)
}

// removeIfTyped: removes from `ev` (the events object, modified in place) the
// entries whose command satisfies `match`; an emptied group disappears, an
// emptied event too (like `Merge`). Returns the removed commands, in
// file order.
func removeIfTyped(ev *orderedObj, match func(string) bool) []string {
	var removedOnes []string
	for _, evt := range ev.keys() {
		removedOnes = append(removedOnes, removeFromEvent(ev, evt, match)...)
	}
	return removedOnes
}

func removeFromEvent(ev *orderedObj, evt string, match func(string) bool) []string {
	evNode, _ := ev.get(evt)
	groups, ok := evNode.asArray()
	if !ok {
		return nil // not a list: not ours, left as is
	}
	var removedOnes []string
	var guard []*jsonNode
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
		ev.del(evt)
		return removedOnes
	}
	ev.set(evt, arrayNode(guard))
	return removedOnes
}

func removeFromGroup(gv *jsonNode, match func(string) bool) ([]string, bool, bool) {
	g := gv.asObj()
	hooksNode, _ := g.get("hooks")
	hooksArr, hasHooks := hooksNode.asArray()
	if g == nil || !hasHooks {
		return nil, true, false
	}
	var removedOnes []string
	var remaining []*jsonNode
	for _, hv := range hooksArr {
		h := hv.asObj()
		cmdNode, _ := h.get("command")
		cmd, _ := cmdNode.asString()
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
	g.set("hooks", arrayNode(remaining))
	return removedOnes, true, true
}

// Old: the commands of the hooks that satisfy `pred` (read only; missing
// file: none).
func (f ToolFile) Old(match func(string) bool) ([]string, error) {
	return f.asTyped().old(match)
}

func (f toolFileTyped) old(match func(string) bool) ([]string, error) {
	r, exists, err := readSettingsTyped(f.Path)
	if err != nil || !exists {
		return nil, err
	}
	ev, err := f.Events(r, false)
	if err != nil || ev == nil {
		return nil, err
	}
	return removeIfTyped(ev, match), nil // on the copy that was read: nothing is written
}

// RemoveOld: removes from the file the hooks that satisfy `pred`, a
// backup before writing (file mode kept), nothing written if there is
// nothing to remove. Returns what was done (one line).
func (f ToolFile) RemoveOld(match func(string) bool, backups string) (string, error) {
	return f.asTyped().removeOld(match, backups)
}

func (f toolFileTyped) removeOld(match func(string) bool, backups string) (string, error) {
	r, exists, err := readSettingsTyped(f.Path)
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
		removedOnes = removeIfTyped(ev, match)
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
	if err := machine.WriteAtomic(f.Path, []byte(r.dumps(2)+"\n"), mode); err != nil {
		return "", err
	}
	return fmt.Sprintf("hooks %s: %d entry(ies) from previous installation removed from %s, backup %s",
		f.Name, len(removedOnes), f.Path, saved), nil
}
