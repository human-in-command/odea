package zcode

import (
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. ZCode does not read `.mcp.json` and Odea
// does not pass it (projectMCPNotice only names the servers); the global files
// are read by checkGlobalMCP.
func (*ZCode) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

// GlobalMCPFiles: contract.MCPDeclarer, the files checkGlobalMCP reads.
func (z *ZCode) GlobalMCPFiles() []contract.GlobalMCPFile {
	if z.home == "" {
		return nil
	}
	return []contract.GlobalMCPFile{
		{Path: filepath.Join(z.home, ".zcode", "cli", "config.json"), KeyPath: []string{"mcp", "servers"}},
		{Path: filepath.Join(z.home, ".agents", "mcp.json"), KeyPath: []string{"mcpServers"}},
	}
}

var _ contract.MCPDeclarer = (*ZCode)(nil)
