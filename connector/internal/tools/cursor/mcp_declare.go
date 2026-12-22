package cursor

import (
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. Odea translates `.mcp.json` into the
// project's `.cursor/mcp.json` (mcp.go); the global file is read by
// checkGlobalMCP.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPTranslated, apiv3.GlobalMCPAuditable
}

// GlobalMCPFiles: contract.MCPDeclarer, the file checkGlobalMCP reads.
func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	if a.cursorFolder == "" {
		return nil
	}
	return []contract.GlobalMCPFile{{Path: filepath.Join(a.cursorFolder, "mcp.json"), KeyPath: []string{"mcpServers"}}}
}

var _ contract.MCPDeclarer = (*Agent)(nil)
