package claude

// Claude Code's pointer 2: its hooks in `<claude>/settings.json`,
// `hooks.<Event>` — moved from `installation/hooks.go`: it is a trait of the
// tool, not of installation in general (see `internal/hooks` for what is common
// to the tools, and contrat.Hooks for what `installation` expects from it).

import (
	"os"
	"path/filepath"

	"odea/connector/internal/hooks"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

// quoteBinary: the agent binary, quoted for a shell line.
func quoteBinary(bin string) string { return hooks.Quote(bin) }

// ClaudeHooks: Claude Code's four hooks. PermissionRequest waits for Odea's
// answer until its deadline (PermissionDeadline); its `timeout` is longer, so
// that the hook shim hands back control itself. Stop checks whether work was
// merged into the main branch to ask the at-most-once repository question.
func ClaudeHooks(bin string) []hooks.Hook {
	b := quoteBinary(bin)
	return []hooks.Hook{
		{Event: "SessionStart", Command: b + " shim claude start"},
		{Event: "PreToolUse", Matcher: "Bash", Command: b + " shim claude pre-tool", Timeout: 10},
		{Event: "PermissionRequest", Command: b + " shim claude permission", Timeout: PermissionHookTimeout},
		{Event: "Stop", Command: b + " shim claude stop", Timeout: 10},
	}
}

func claudeEntry(h hooks.Hook) *hooks.Object {
	o := hooks.NewObject()
	o.Set("type", hooks.StringNode("command"))
	o.Set("command", hooks.StringNode(h.Command))
	if h.Timeout > 0 {
		o.Set("timeout", hooks.IntNode(h.Timeout))
	}
	return o
}

// ClaudeFile: `<directory>/settings.json`, `hooks`.
func ClaudeFile(folder string) hooks.ToolFile {
	return hooks.ToolFile{Name: "claude", Path: filepath.Join(folder, "settings.json"), Factory: claudeEntry,
		Events: func(r *hooks.Object, create bool) (*hooks.Object, error) {
			return hooks.SubObject(r, "hooks", create, nil)
		}}
}

// Install: contrat.Hooks.
func (c *Claude) Install(binary string) (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	res, err := ClaudeFile(c.root).InstallHooks(ClaudeHooks(binary), ch.Backups)
	if err != nil {
		return "", err
	}
	cmd := ""
	if c.storedLoginQuotaDisabled() {
		cmd = quoteBinary(binary) + " shim claude statusline"
	}
	if err := syncStatusLine(filepath.Join(c.root, "settings.json"), cmd, ch.Backups); err != nil {
		return "", err
	}
	return res, nil
}

// Verify: contrat.Hooks — "en place", "absent", "incomplets (path)" or
// "aucun (outil non branché)" (`odea installer`, pointer report).
func (c *Claude) Verify() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	st := hooks.State(ClaudeFile(c.root), ClaudeHooks(ch.Binary))
	if st == "in place" {
		path := filepath.Join(c.root, "settings.json")
		if c.storedLoginQuotaDisabled() {
			if statusLineNeedsInstall(path, quoteBinary(ch.Binary)+" shim claude statusline") {
				return "incomplete (" + path + ")", nil
			}
		} else if statusLineNeedsRemoval(path) {
			return "incomplete (" + path + ")", nil
		}
	}
	return st, nil
}

// Remove: contrat.Hooks.
func (c *Claude) Remove() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	res, err := ClaudeFile(c.root).InstallHooks(nil, ch.Backups)
	if err != nil {
		return "", err
	}
	if err := syncStatusLine(filepath.Join(c.root, "settings.json"), "", ch.Backups); err != nil {
		return "", err
	}
	return res, nil
}

func readStatusLine(path string) (hasField bool, cmd string, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, "", false
	}
	v, err := parseOrderedJSON(b)
	if err != nil {
		return false, "", false
	}
	r, isObj := v.(*orderedObj)
	if !isObj || r == nil {
		return false, "", false
	}
	if !r.Has("statusLine") || r.Get("statusLine") == nil {
		return false, "", true
	}
	cur, isCurObj := r.Get("statusLine").(*orderedObj)
	if !isCurObj || cur == nil {
		return true, "", true
	}
	c, _ := cur.Get("command").(string)
	return true, c, true
}

func statusLineNeedsInstall(path, wantCmd string) bool {
	hasField, cmd, ok := readStatusLine(path)
	if !ok {
		return false
	}
	if !hasField {
		return true
	}
	return hooks.IsOurs(cmd) && cmd != wantCmd
}

func statusLineNeedsRemoval(path string) bool {
	hasField, cmd, ok := readStatusLine(path)
	return ok && hasField && hooks.IsOurs(cmd)
}

func syncStatusLine(path, wantCmd, backups string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	v, err := parseOrderedJSON(b)
	if err != nil {
		return nil
	}
	r, isObj := v.(*orderedObj)
	if !isObj || r == nil {
		return nil
	}
	before := ClaudeJSON(r)
	cur, _ := r.Get("statusLine").(*orderedObj)
	if wantCmd == "" {
		if cur != nil {
			if cmd, _ := cur.Get("command").(string); hooks.IsOurs(cmd) {
				r.Del("statusLine")
			}
		}
	} else {
		curCmd, _ := cur.Get("command").(string)
		if !r.Has("statusLine") || r.Get("statusLine") == nil || (cur != nil && hooks.IsOurs(curCmd)) {
			sl := newOrderedObj()
			sl.Set("type", "command")
			sl.Set("command", wantCmd)
			r.Set("statusLine", sl)
		}
	}
	after := ClaudeJSON(r)
	if after == before {
		return nil
	}
	if backups != "" {
		if _, err := machine.Backup(path, backups); err != nil {
			return err
		}
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	return machine.WriteAtomic(path, []byte(after+"\n"), mode)
}

// OldHooks: contract.OldHooksCleaner.
func (c *Claude) OldHooks() (string, []string, error) {
	f := ClaudeFile(c.root)
	l, err := f.Old(hooks.IsOldAgora)
	return f.Path, l, err
}

// RemoveOldHooks: contract.OldHooksCleaner.
func (c *Claude) RemoveOldHooks() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return ClaudeFile(c.root).RemoveOld(hooks.IsOldAgora, ch.Backups)
}
