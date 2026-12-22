package codex

import (
	"os"
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

// systemFolder holds Codex's machine-wide files on Unix.
const systemFolder = "/etc/codex"

// MCPModes: contract.MCPDeclarer. Odea does not pass `.mcp.json` to Codex. The
// `[mcp_servers]` of the user and machine files are read by checkGlobalMCP;
// servers brought by plugins, the account or macOS managed preferences are not
// in those files.
func (*Codex) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

// globalMCPFiles: the files the daemon reads, its CODEX_HOME being c.home.
func (c *Codex) globalMCPFiles(goos string, env []string) []contract.GlobalMCPFile {
	paths := []string{filepath.Join(c.home, "config.toml")}
	if goos == "windows" {
		if d := mcpconf.EnvValue(env, "ProgramData"); d != "" {
			paths = append(paths, filepath.Join(d, "OpenAI", "Codex", "config.toml"))
		}
		paths = append(paths, filepath.Join(c.home, "managed_config.toml"))
	} else {
		paths = append(paths, filepath.Join(systemFolder, "config.toml"), filepath.Join(systemFolder, "managed_config.toml"))
	}
	files := make([]contract.GlobalMCPFile, len(paths))
	for i, p := range paths {
		files[i] = contract.GlobalMCPFile{Path: p, KeyPath: []string{"mcp_servers"},
			Syntax: mcpconf.SyntaxTOML, Format: mcpconf.FormatEnabledKey}
	}
	return files
}

// GlobalMCPFiles: contract.MCPDeclarer, the files checkGlobalMCP reads.
func (c *Codex) GlobalMCPFiles() []contract.GlobalMCPFile {
	return c.globalMCPFiles(c.machine.Name(), os.Environ())
}

// checkGlobalMCP audits the global servers before the daemon is given a turn.
func (c *Codex) checkGlobalMCP() error {
	return c.Audit(c.conf.GlobalMCPs(), c.GlobalMCPFiles())
}

var (
	_ contract.MCPDeclarer     = (*Codex)(nil)
	_ contract.GlobalMCPPolicy = (*Codex)(nil)
)
