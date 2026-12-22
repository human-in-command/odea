package claude

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// MCPModes: contract.MCPDeclarer. Native, on two proofs: the connector starts
// the tool in the project folder (`c.Dir = folder` in launch.go), and the tool
// itself reads `.mcp.json` there (its documented behavior). Its user-level
// MCP configuration is merged by the tool and not read by Odea: unauditable.
func (*Claude) MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope) {
	return apiv3.ProjectMCPNative, apiv3.GlobalMCPUnauditable
}

// GlobalMCPFiles: contract.MCPDeclarer. None: the scope is unauditable.
func (*Claude) GlobalMCPFiles() []contract.GlobalMCPFile { return nil }

var _ contract.MCPDeclarer = (*Claude)(nil)
