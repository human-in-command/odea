package codex

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. Odea does not pass `.mcp.json` to Codex and
// does not read its global MCP configuration.
func (*Codex) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPUnsupported, apiv3.GlobalMCPUnauditable
}

// GlobalMCPFiles: contract.MCPDeclarer. None: the scope is unauditable.
func (*Codex) GlobalMCPFiles() []contract.GlobalMCPFile { return nil }

var _ contract.MCPDeclarer = (*Codex)(nil)
