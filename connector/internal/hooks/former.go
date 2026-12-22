package hooks

// Former event names: an earlier connector wrote its hooks with French event
// names (`odea cale zcode demarrer`, `shim cursor-ide apres-outil`). Odea-era
// binaries (since the rename to Odea) accept both names, so a hook that calls
// the current binary can be rewritten safely. A hook that calls the old agora
// binary is left alone: that binary only knows the French names, and rewriting
// it would break a hook that works. Only the event word changes: no entry is
// added, no foreign entry or setting is touched.

import (
	"fmt"
	"os"
	"regexp"

	"odea/connector/internal/machine"
)

// reFormer: a hook command of the current binary (`~/.odea/bin/odea`, its
// `.exe` and the quoted forms of Windows too), its shim verb (`shim`, or the
// older alias `cale`), and the tool and event at the end: `zcode demarrer`.
var reFormer = regexp.MustCompile(`\.odea[/\\]bin[/\\]odea(?:\.exe)?['"]? (?:shim|cale) ([a-z-]+ [a-z-]+)$`)

// renamedCommand: the command with its former event name replaced by the
// current one. `renames` is keyed by the tool and the former event (`zcode
// demarrer`), and maps to the tool and the current event (`zcode start`).
func renamedCommand(cmd string, renames map[string]string) (string, bool) {
	loc := reFormer.FindStringSubmatchIndex(cmd)
	if loc == nil {
		return cmd, false
	}
	cur, ok := renames[cmd[loc[2]:loc[3]]]
	if !ok {
		return cmd, false
	}
	return cmd[:loc[2]] + cur + cmd[loc[3]:], true
}

// renameNode walks a settings node and renames the commands it finds; it
// returns how many it renamed.
func renameNode(n *Node, renames map[string]string) int {
	if o := n.AsObject(); o != nil {
		return renameObject(o, renames)
	}
	arr, ok := n.AsArray()
	if !ok {
		return 0
	}
	count := 0
	for _, x := range arr {
		count += renameNode(x, renames)
	}
	return count
}

func renameObject(o *Object, renames map[string]string) int {
	count := 0
	for _, k := range o.Keys() {
		v, ok := o.Get(k)
		if !ok {
			continue
		}
		if s, isStr := v.AsString(); isStr && k == "command" {
			if cur, hit := renamedCommand(s, renames); hit {
				count++
				o.Set(k, StringNode(cur))
			}
			continue
		}
		count += renameNode(v, renames)
	}
	return count
}

// RenameFormer: rewrites the former event names of the commands of the current
// binary, a backup before writing (file mode kept). Nothing is written when
// nothing needs renaming. Returns how many commands were renamed; an error (a
// file that cannot be backed up or written) leaves the file as it was.
func (f ToolFile) RenameFormer(renames map[string]string, backups string) (int, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil || !exists {
		return 0, err
	}
	n := renameObject(r, renames) // on the copy that was read: written below only if it changed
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
