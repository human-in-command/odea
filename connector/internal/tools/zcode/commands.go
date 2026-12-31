package zcode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/machine"
)

// ModeOf: ZCode's permission mode for the one Odea asks for (`bypassPermissions`
// and unknown: yolo, a deliberate decision).
func ModeOf(permission string) string {
	for _, m := range zcodeModes {
		if m == permission {
			return m
		}
	}
	return "yolo"
}

func (*ZCode) LaunchModeFor(permission string) string { return ModeOf(permission) }

func LaunchEnv(base []string, extra map[string]string, role string) []string {
	return machine.LaunchEnv(base, discardedEnv, extra, role,
		[2]string{"ZCODE_MESSAGE_ENABLED", "1"}, [2]string{"ELECTRON_RUN_AS_NODE", "1"})
}

// The ZCode app embeds the CLI: its script (`resources/glm/zcode.cjs`) goes first, the app running as Node
// (`ELECTRON_RUN_AS_NODE=1`). A `.cmd`/`.bat` goes through `cmd.exe`: CreateProcess does not run scripts.
func cliLine(binary, script, goos string) []string {
	if goos == "windows" {
		switch filepath.Ext(strings.ToLower(binary)) {
		case ".cmd", ".bat":
			return []string{"cmd.exe", "/c", binary}
		}
	}
	if script != "" {
		return []string{binary, script}
	}
	return []string{binary}
}

func scriptCLI(binary string) string {
	s := filepath.Join(machine.Dir(machine.RealPath(binary)), "resources", "glm", "zcode.cjs")
	if machine.IsRegularFile(s) {
		return s
	}
	return ""
}

func ResumeText(msgFiles []string) (string, []string) {
	var b strings.Builder
	b.WriteString(resumeHeader)
	var taken []string
	for _, f := range msgFiles {
		body, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var env struct {
			Content string `json:"content"`
		}
		if json.Unmarshal(body, &env) != nil || env.Content == "" {
			continue
		}
		chunk := "\n\n" + env.Content
		if len(taken) > 0 && b.Len()+len(chunk) > promptMax {
			break
		}
		b.WriteString(chunk)
		taken = append(taken, f)
	}
	return b.String(), taken
}
