package connector

// The service runs with a reduced PATH (`~/.local/bin:/usr/local/bin:/usr/bin:/bin`), which
// does not find a Claude installed by nvm. So the installer stores the detected path in
// `tools.<outil>.binary`, and startup repairs it when that path vanishes (nvm changes it silently).

import (
	"fmt"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

type ExecutableTool struct {
	Tool, Executable string
}

func Executables(tools []contract.Tool) []ExecutableTool {
	var out []ExecutableTool
	for _, o := range tools {
		if e, ok := o.(contract.ExecutableName); ok {
			out = append(out, ExecutableTool{Tool: o.Name(), Executable: e.ExecutableName()})
		}
	}
	return out
}

// samePath: two spellings of a same path (filepath.Clean; on Windows,
// case-insensitive and `/` like `\`).
func samePath(a, b, goos string) bool {
	if a == "" || b == "" {
		return false
	}
	if goos == "windows" {
		n := func(s string) string { return path.Clean(strings.ReplaceAll(s, `\`, "/")) }
		return strings.EqualFold(n(a), n(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// A legacy boolean for the tool (older configuration files) is replaced by the section.
func writableToolSection(conf *config.MachineConfig, tool string) *config.ToolConfig {
	if conf.Tools == nil {
		conf.Tools = map[string]*config.ToolConfig{}
	}
	s := conf.Tools[tool]
	if s == nil || s.Disabled {
		s = &config.ToolConfig{}
		conf.Tools[tool] = s
	}
	return s
}

func ConfiguredBinary(conf *config.MachineConfig, tool string) string {
	if s := conf.ToolSection(tool); s != nil && !s.Disabled {
		return s.Binary
	}
	return ""
}

func SetBinaries(conf *config.MachineConfig, paths map[string]string) bool {
	change := false
	var names []string
	for n := range paths {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := paths[n]
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		if c := ConfiguredBinary(conf, n); c != "" && (samePath(c, p, runtime.GOOS) || machine.IsExecutable(machine.Expand(c), runtime.GOOS)) {
			continue
		}
		writableToolSection(conf, n).Binary = p
		change = true
	}
	return change
}

func RepairBinaries(conf *config.MachineConfig, tools []ExecutableTool, home string, path func(exe string) string) ([]string, bool) {
	return reparerBinaires(conf, tools, home, path, runtime.GOOS)
}

func reparerBinaires(conf *config.MachineConfig, tools []ExecutableTool, home string, path func(exe string) string, goos string) ([]string, bool) {
	var lines []string
	change := false
	for _, o := range tools {
		configured := ConfiguredBinary(conf, o.Tool)
		if configured != "" {
			if machine.IsExecutable(machine.Expand(configured), goos) || samePath(path(o.Executable), machine.Expand(configured), goos) {
				continue
			}
			if p := machine.KnownExecutable(home, o.Executable, goos); p != "" {
				writableToolSection(conf, o.Tool).Binary = p
				change = true
				lines = append(lines, fmt.Sprintf("%s: configured binary %s missing, found at %s (config.json updated)", o.Tool, configured, p))
			} else if p := path(o.Executable); p != "" {
				writableToolSection(conf, o.Tool).Binary = p
				change = true
				lines = append(lines, fmt.Sprintf("%s: configured binary %s missing, found in PATH at %s (config.json updated)", o.Tool, configured, p))
			} else {
				lines = append(lines, fmt.Sprintf("%s: configured binary %s missing, not found elsewhere (tools.%s.binary in ~/.odea/config.json, or odea install --review)", o.Tool, configured, o.Tool))
			}
			continue
		}
		if path(o.Executable) != "" {
			continue
		}
		if p := machine.KnownExecutable(home, o.Executable, goos); p != "" {
			writableToolSection(conf, o.Tool).Binary = p
			change = true
			lines = append(lines, fmt.Sprintf("%s: outside service PATH, found at %s (written to config.json, tools.%s.binary)", o.Tool, p, o.Tool))
		}
	}
	return lines, change
}
