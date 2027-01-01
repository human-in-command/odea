package cursor

import (
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPTranslated, apiv3.GlobalMCPAuditable
}

func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	if a.cursorFolder == "" {
		return nil
	}
	return []contract.GlobalMCPFile{{Path: filepath.Join(a.cursorFolder, "mcp.json"), KeyPath: []string{"mcpServers"}}}
}

var _ contract.MCPDeclarer = (*Agent)(nil)
