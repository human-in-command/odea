package claude

import (
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
)

func (*Claude) IdentificationVariables() []string { return []string{"CLAUDE_CODE_SESSION_ID"} }

// AddFields: contract.DeclarationFields — the pid and the shell (already
// formatted: base name, truncated to 40 runes, without `.exe`); the system
// (os/kernel/arch/wsl/version) is merged in by the caller, which already knows it.
func (c *Claude) AddFields(sig contract.Signal) contract.ToolFields {
	rawShell := sig.Shell
	shell := filepath.Base(strings.ReplaceAll(rawShell, `\`, "/"))
	if rawShell == "" {
		shell = ""
	}
	if strings.HasSuffix(strings.ToLower(shell), ".exe") {
		shell = shell[:len(shell)-4]
	}
	if shell != "" {
		if r := []rune(shell); len(r) > 40 {
			shell = string(r[:40])
		}
	}
	return contract.ToolFields{PID: sig.PID, Shell: shell}
}
