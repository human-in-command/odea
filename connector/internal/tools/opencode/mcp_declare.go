package opencode

import (
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

// OpenCode does not read `.mcp.json`: it merges the `mcp` servers of its
// user-level files, which checkGlobalMCP reads.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

// User-level files an opencode turn merges: the configuration folder,
// `~/.opencode`, then OPENCODE_CONFIG and OPENCODE_CONFIG_DIR.
func (a *Agent) globalMCPFiles(env []string) []contract.GlobalMCPFile {
	value := func(name string) string { return strings.TrimSpace(mcpconf.EnvValue(env, name)) }
	base := value("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(a.Home, ".config")
	}
	names := []string{"config.json", "opencode.json", "opencode.jsonc"}
	folders := []string{filepath.Join(base, "opencode"), filepath.Join(a.Home, ".opencode")}
	if d := value("OPENCODE_CONFIG_DIR"); d != "" {
		folders = append(folders, machine.Expand(d))
	}
	var paths []string
	for _, folder := range folders {
		for _, name := range names {
			paths = append(paths, filepath.Join(folder, name))
		}
	}
	if f := value("OPENCODE_CONFIG"); f != "" {
		paths = append(paths, machine.Expand(f))
	}
	files := make([]contract.GlobalMCPFile, len(paths))
	for i, p := range paths {
		files[i] = contract.GlobalMCPFile{Path: p, KeyPath: []string{"mcp"}, Format: mcpconf.FormatEnabledKey, Comments: true}
	}
	return files
}

func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	return a.globalMCPFiles(a.turnEnv(a.confEnv(), ""))
}

func (a *Agent) checkGlobalMCP(env []string) error {
	return a.Audit(a.Conf.GlobalMCPs(), a.globalMCPFiles(env))
}

var (
	_ contract.MCPDeclarer     = (*Agent)(nil)
	_ contract.GlobalMCPPolicy = (*Agent)(nil)
)
