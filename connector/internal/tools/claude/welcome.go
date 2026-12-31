package claude

import (
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
)

func (*Claude) IdentificationVariables() []string { return []string{"CLAUDE_CODE_SESSION_ID"} }

// The shell is already formatted: base name, at most 40 runes, without `.exe`.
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
