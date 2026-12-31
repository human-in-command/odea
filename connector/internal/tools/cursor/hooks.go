package cursor

// Cursor's hooks.json is a FLAT list per event (no `matcher`/`hooks` group, unlike Claude Code). The file
// is shared with the user: our entries are merged and removed, never overwritten. A file that only holds
// what installation created (version 1, empty hooks) is deleted.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/hooks"
	"odea/connector/internal/state"
)

// quote: the binary for the command line of a hook. On Windows, Cursor runs its
// hooks through powershell (measured): a quoted path is a string there, the call
// operator `&` is needed.
func quote(bin, goos string) string {
	if goos == "windows" {
		return "& '" + strings.ReplaceAll(bin, "'", "''") + "'"
	}
	return hooks.Quote(bin)
}

func CursorHooks(bin, goos string) []hooks.Hook {
	b := quote(bin, goos) + " shim " + IDETool + " "
	return []hooks.Hook{
		{Event: "sessionStart", Command: b + "start"},
		{Event: "beforeSubmitPrompt", Command: b + "prompt"},
		{Event: "postToolUse", Command: b + "after-tool"},
		{Event: "stop", Command: b + "stop"},
	}
}

// Their own entries, beside the IDE's: the owner confirms the two tools apart.
func AgentHooks(bin, goos string) []hooks.Hook {
	b := quote(bin, goos) + " shim " + AgentTool + " "
	return []hooks.Hook{
		{Event: "sessionStart", Command: b + "start"},
		{Event: "postToolUse", Command: b + "after-tool"},
	}
}

func isAgentHook(cmd string) bool {
	return hooks.IsOurs(cmd) && strings.Contains(cmd, " "+AgentTool+" ")
}

func isIDEHook(cmd string) bool { return hooks.IsOurs(cmd) && !isAgentHook(cmd) }

func cursorEntry(h hooks.Hook) *hooks.Object {
	o := hooks.NewObject()
	o.Set("command", hooks.StringNode(h.Command))
	return o
}

func CursorFile(folder string) hooks.ToolFile { return cursorHooksFile("cursor", folder, isIDEHook) }

func AgentFile(folder string) hooks.ToolFile { return cursorHooksFile(AgentTool, folder, isAgentHook) }

func cursorHooksFile(name, folder string, ours func(string) bool) hooks.ToolFile {
	return hooks.ToolFile{Name: name, Path: filepath.Join(folder, "hooks.json"), Factory: cursorEntry,
		Merge: func(ev *hooks.Object, wanted []hooks.Hook, build func(hooks.Hook) *hooks.Object) error {
			return hooks.MergeFlat(ev, wanted, build, ours)
		},
		Events: func(r *hooks.Object, create bool) (*hooks.Object, error) {
			if create && !r.Has("hooks") && !r.Has("version") {
				r.Set("version", hooks.IntNode(1))
			}
			return hooks.SubObject(r, "hooks", create, nil)
		}}
}

// FormerNames: the event names an earlier connector wrote in the IDE's hook
// commands (`shim cursor-ide demarrer`), by the current name. The shim still
// accepts them; the connector rewrites them at its start.
var FormerNames = map[string]string{
	IDETool + " demarrer":    IDETool + " start",
	IDETool + " invite":      IDETool + " prompt",
	IDETool + " apres-outil": IDETool + " after-tool",
}

func (i *IDE) RenameFormerHooks() (int, error) {
	ch, err := state.Here()
	if err != nil {
		return 0, err
	}
	return CursorFile(i.cursorFolder).RenameFormer(FormerNames, ch.Backups)
}

func (i *IDE) Install(binary string) (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return CursorFile(i.cursorFolder).InstallHooks(CursorHooks(binary, i.machine.Name()), ch.Backups)
}

func (i *IDE) Verify() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return hooks.State(CursorFile(i.cursorFolder), CursorHooks(ch.Binary, i.machine.Name())), nil
}

func (i *IDE) Remove() (string, error) { return removeHooks(CursorFile(i.cursorFolder)) }

func (a *Agent) Install(binary string) (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return AgentFile(a.cursorFolder).InstallHooks(AgentHooks(binary, a.Goos), ch.Backups)
}

func (a *Agent) Verify() (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	return hooks.State(AgentFile(a.cursorFolder), AgentHooks(ch.Binary, a.Goos)), nil
}

func (a *Agent) Remove() (string, error) { return removeHooks(AgentFile(a.cursorFolder)) }

func removeHooks(f hooks.ToolFile) (string, error) {
	ch, err := state.Here()
	if err != nil {
		return "", err
	}
	l, err := f.InstallHooks(nil, ch.Backups)
	if err != nil {
		return "", err
	}
	stripped, err := removeInstallationHooks(f.Path)
	if err != nil {
		return "", err
	}
	if stripped {
		return fmt.Sprintf("hooks %s: removed, file deleted (%s)", f.Name, f.Path), nil
	}
	return l, nil
}

func installationOnlyBytes(b []byte) bool {
	var top map[string]json.RawMessage
	if !isJSONObject(b) || json.Unmarshal(b, &top) != nil || len(top) != 2 {
		return false
	}
	vRaw, hasV := top["version"]
	hRaw, hasH := top["hooks"]
	if !hasV || !hasH {
		return false
	}
	var ver int
	if json.Unmarshal(vRaw, &ver) != nil || ver != 1 {
		return false
	}
	var hooksMap map[string]json.RawMessage
	if !isJSONObject(hRaw) || json.Unmarshal(hRaw, &hooksMap) != nil || hooksMap == nil || len(hooksMap) != 0 {
		return false
	}
	return true
}

func removeInstallationHooks(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !installationOnlyBytes(b) {
		return false, nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, nil
}

var (
	_ contract.Hooks       = (*Agent)(nil)
	_ contract.FormerHooks = (*IDE)(nil)
)
