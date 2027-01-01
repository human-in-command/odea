package hooks

// Earlier connectors wrote French event names into hooks. Odea binaries accept both,
// so a hook of the current binary can be rewritten; a hook of the old agora binary
// is left alone, as it only knows the French names. Foreign entries are not touched.

import (
	"fmt"
	"os"
	"regexp"

	"odea/connector/internal/machine"
)

// Old hooks use the `cale` verb, an alias of `shim`: both are matched, quoted
// forms on Windows included.
var reFormer = regexp.MustCompile(`\.odea[/\\]bin[/\\]odea(?:\.exe)?['"]? (?:shim|cale) ([a-z-]+ [a-z-]+)$`)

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

// A backup is taken before any write and the file mode is kept; on error the file
// is left as it was. Nothing is written when nothing needs renaming.
func (f ToolFile) RenameFormer(renames map[string]string, backups string) (int, error) {
	r, exists, err := readSettings(f.Path)
	if err != nil || !exists {
		return 0, err
	}
	n := renameObject(r, renames)
	if n == 0 {
		return 0, nil
	}
	if _, err := machine.Backup(f.Path, backups); err != nil {
		return 0, fmt.Errorf("cannot back up %s (%w): nothing written", f.Path, err)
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
