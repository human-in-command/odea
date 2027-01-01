package codex

// Codex's four hooks go into $CODEX_HOME/hooks.json (measured, 0.167.2).
// The file is the user's: our entries are merged (hooks.IsOurs), never overwritten; a backup precedes each write.
// Codex runs a new hook only once approved: Odea approves its own (trust.go).

import (
	"path/filepath"
	"strings"

	"odea/connector/internal/hooks"
	"odea/connector/internal/state"
)

// contextLimit: additionalContextLimit of SessionStart, in tokens (Codex
// default 2,500: beyond it, only a preview reaches the model).
const contextLimit = 5000

// SessionEnd runs for 3 s at most, Codex's limit.
func CodexHooks(bin string) []hooks.Hook {
	b := hooks.Quote(bin) + " shim codex "
	return []hooks.Hook{
		{Event: "SessionStart", Command: b + "start", Timeout: 60},
		{Event: "Stop", Command: b + "stop", Timeout: 10},
		{Event: "SessionEnd", Command: b + "end", Timeout: 3},
		{Event: "PermissionRequest", Command: b + "permission", Timeout: 5},
	}
}

func codexEntry(h hooks.Hook) *hooks.Object {
	o := hooks.NewObject()
	o.Set("type", hooks.StringNode("command"))
	o.Set("command", hooks.StringNode(h.Command))
	if h.Timeout > 0 {
		o.Set("timeout", hooks.IntNode(h.Timeout))
	}
	if h.Event == "SessionStart" {
		o.Set("additionalContextLimit", hooks.IntNode(contextLimit))
	}
	return o
}

func CodexFile(folder string) hooks.ToolFile {
	return hooks.ToolFile{Name: "codex", Path: filepath.Join(folder, "hooks.json"), Factory: codexEntry,
		Events: func(r *hooks.Object, create bool) (*hooks.Object, error) {
			return hooks.SubObject(r, "hooks", create, nil)
		}}
}

const approvalNote = " — approve in Codex (/hooks)"

// Once the hooks are installed, Odea approves its own (trust.go); a failed
// approval does not fail the installation.
func (c *Codex) Install(binary string) (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	l, err := CodexFile(c.home).InstallHooks(CodexHooks(binary), ch.Backups)
	if err != nil {
		return "", err
	}
	a, err := c.ApproveOurHooks(ch.Backups)
	if err != nil {
		return l + approvalNote + " (" + err.Error() + ")", nil
	}
	return l + " — " + strings.TrimPrefix(a, "hooks codex : "), nil
}

// Read-only: neither a daemon connection nor a write, since `odea etat` calls
// it on all tools.
func (c *Codex) Verify() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return hooks.State(CodexFile(c.home), CodexHooks(ch.Binary)), nil
}

// Started at connector start (RepairHooks), without waiting: the connector joins the daemon even without a Codex session,
// and on that join our unapproved hooks are approved (trust.go).
func (c *Codex) Join() { c.Daemon() }

func (c *Codex) Remove() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return CodexFile(c.home).InstallHooks(nil, ch.Backups)
}
