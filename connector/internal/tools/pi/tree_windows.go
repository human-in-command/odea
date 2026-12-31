//go:build windows

package pi

// `pi.cmd` must never go through cmd.exe, which re-parses its command line: the arguments travel in environment variables.
// The call goes through the `.ps1` npm ships beside it.

import (
	"fmt"
	"path/filepath"
	"strings"
)

func wrapCommand(argv []string, env *[]string) []string {
	if len(argv) == 0 {
		return argv
	}
	bin := argv[0]
	ext := strings.ToLower(filepath.Ext(bin))
	if ext != ".cmd" && ext != ".bat" {
		return argv
	}
	ps1 := bin[:len(bin)-len(ext)] + ".ps1"
	call := []string{"&", "$env:ODEA_PI_PS1"}
	for n, a := range argv[1:] {
		k := fmt.Sprintf("ODEA_PI_A%d", n)
		*env = append(*env, k+"="+a)
		call = append(call, "$env:"+k)
	}
	*env = append(*env, "ODEA_PI_PS1="+ps1)
	return []string{"powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", strings.Join(call, " ") + "; exit $LASTEXITCODE"}
}
