package gemini

import (
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. Odea resolves `.mcp.json` and passes the
// servers over ACP (mcp.go); the global file is read by checkGlobalMCP.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPInjected, apiv3.GlobalMCPAuditable
}

// GlobalMCPFiles: contract.MCPDeclarer, the file checkGlobalMCP reads.
func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	if a.configFolder == "" {
		return nil
	}
	return []contract.GlobalMCPFile{{Path: filepath.Join(a.configFolder, "mcp_config.json"), KeyPath: []string{"mcpServers"}}}
}

var _ contract.MCPDeclarer = (*Agent)(nil)
