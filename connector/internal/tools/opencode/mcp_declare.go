package opencode

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. Odea does not pass `.mcp.json` to OpenCode and
// does not read its global MCP configuration.
func (*Agent) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPUnauditable
}

// GlobalMCPFiles: contract.MCPDeclarer. None: the scope is unauditable.
func (*Agent) GlobalMCPFiles() []contract.GlobalMCPFile { return nil }

var _ contract.MCPDeclarer = (*Agent)(nil)
