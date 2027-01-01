package dsh

import (
	"path/filepath"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// Odea does not pass `.mcp.json` to DSH. The audit reads only the connector-owned
// patch files: servers a plugin package or a profile bundle brings are not seen.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPAuditable
}

func (a *Agent) GlobalMCPFiles() []contract.GlobalMCPFile {
	paths := []string{
		filepath.Join(a.homeDir, "profiles", "headless", "cordis.patch.yml"),
		filepath.Join(a.homeDir, "cordis.patch.yml"),
	}
	files := make([]contract.GlobalMCPFile, len(paths))
	for i, p := range paths {
		files[i] = contract.GlobalMCPFile{Path: p, Names: patchServers}
	}
	return files
}

func (a *Agent) checkGlobalMCP() error {
	return a.Audit(a.Conf.GlobalMCPs(), a.GlobalMCPFiles())
}

var (
	_ contract.MCPDeclarer     = (*Agent)(nil)
	_ contract.GlobalMCPPolicy = (*Agent)(nil)
)
