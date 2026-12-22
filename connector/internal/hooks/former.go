package hooks

// Former event names: an earlier connector wrote its hooks with French event
// names (`odea shim zcode demarrer`, `… cursor-ide apres-outil`). The shims
// still accept them, but nothing says whether an old hook is still installed,
// so the connector rewrites them at its start. Only the event word of a command
// of ours changes: no entry is added, no foreign entry or setting is touched.

import (
	"fmt"
	"os"
	"strings"

	"odea/connector/internal/machine"
)

// shimSep: what precedes the tool and the event in a hook command of the shim.
const shimSep = " shim "

// renamedCommand: the command with its former event name replaced by the
// current one. `renames` is keyed by what follows " shim " (`zcode demarrer`).
func renamedCommand(cmd string, renames map[string]string, ours func(string) bool) (string, bool) {
	i := strings.LastIndex(cmd, shimSep)
	if i < 0 || !ours(cmd) {
		return cmd, false
	}
	cur, ok := renames[cmd[i+len(shimSep):]]
	if !ok {
		return cmd, false
	}
	return cmd[:i+len(shimSep)] + cur, true
}

// renameNode walks a settings node and renames the commands of ours it finds
// (write: sets them; otherwise only counts). Returns how many it found.
func renameNode(n *Node, renames map[string]string, ours func(string) bool, write bool) int {
	if o := n.AsObject(); o != nil {
		return renameObject(o, renames, ours, write)
	}
	arr, ok := n.AsArray()
	if !ok {
		return 0
	}
	count := 0
	for _, x := range arr {
		count += renameNode(x, renames, ours, write)
	}
	return count
}

func renameObject(o *Object, renames map[string]string, ours func(string) bool, write bool) int {
	count := 0
	for _, k := range o.Keys() {
		v, ok := o.Get(k)
		if !ok {
			continue
		}
		if s, isStr := v.AsString(); isStr && k == "command" {
			if cur, hit := renamedCommand(s, renames, ours); hit {
				count++
				if write {
					o.Set(k, StringNode(cur))
				}
			}
			continue
		}
		count += renameNode(v, renames, ours, write)
	}
	return count
}

// FormerCount: how many commands of ours in the file still carry a former event
// name. Read only; a missing file has none.
func (f ToolFile) FormerCount(renames map[string]string, ours func(string) bool) (int, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil || !exists {
		return 0, err
	}
	return renameObject(r, renames, ours, false), nil
}

// RenameFormer: rewrites the former event names of the commands of ours, a
// backup before writing (file mode kept). Nothing is written when there is
// nothing to rename. Returns how many commands were renamed; an error (a file
// that cannot be written) leaves the file as it was.
func (f ToolFile) RenameFormer(renames map[string]string, ours func(string) bool, backups string) (int, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil || !exists {
		return 0, err
	}
	n := renameObject(r, renames, ours, true)
	if n == 0 {
		return 0, nil
	}
	if _, err := machine.Backup(f.Path, backups); err != nil {
		return 0, fmt.Errorf("cannot back up %s (%v): nothing written", f.Path, err)
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(f.Path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := machine.WriteAtomic(f.Path, []byte(r.Dumps(2)+"\n"), mode); err != nil {
		return 0, err
	}
	return n, nil
}
