package claude

import (
	"os"

	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

// maxConfigBytes bounds Claude Code's global file, which also keeps the state
// of every project and grows far past mcpconf.MaxFileSize.
const maxConfigBytes = 64 << 20

// MCPModes: native. The connector starts the tool in the project folder, and Claude Code reads `.mcp.json` there (documented).
// Its user-level servers are the top-level `mcpServers` of its global file (checkGlobalMCP).
// Servers from plugins or the account are not in that file.
func (*Claude) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPNative, apiv3.GlobalMCPAuditable
}

func globalMCPFiles(env []string) []contract.GlobalMCPFile {
	return []contract.GlobalMCPFile{{
		Path:     ConfigFile(env),
		KeyPath:  []string{"mcpServers"},
		Format:   mcpconf.FormatEveryEntry,
		MaxBytes: maxConfigBytes,
	}}
}

func (c *Claude) GlobalMCPFiles() []contract.GlobalMCPFile {
	return globalMCPFiles(LaunchEnv(os.Environ(), nil, ""))
}

func (c *Claude) checkGlobalMCP(env []string) error {
	return c.Audit(c.conf.GlobalMCPs(), globalMCPFiles(env))
}

var (
	_ contract.MCPDeclarer     = (*Claude)(nil)
	_ contract.GlobalMCPPolicy = (*Claude)(nil)
)
