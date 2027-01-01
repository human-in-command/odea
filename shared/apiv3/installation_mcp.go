package apiv3

import "slices"

// ProjectMCPMode says what Odea does with a project's `.mcp.json` when it
// launches a tool.
type ProjectMCPMode string

const (
	ProjectMCPNative      ProjectMCPMode = "native"
	ProjectMCPInjected    ProjectMCPMode = "injected"
	ProjectMCPTranslated  ProjectMCPMode = "translated"
	ProjectMCPUnsupported ProjectMCPMode = "unsupported"
)

func AllProjectMCPModes() []ProjectMCPMode {
	return []ProjectMCPMode{ProjectMCPNative, ProjectMCPInjected, ProjectMCPTranslated, ProjectMCPUnsupported}
}

func (m ProjectMCPMode) Valid() bool {
	return slices.Contains(AllProjectMCPModes(), m)
}

// GlobalMCPScope says what Odea knows of the user-level MCP configuration a
// tool merges into every session.
type GlobalMCPScope string

const (
	GlobalMCPIsolated  GlobalMCPScope = "isolated"
	GlobalMCPAuditable GlobalMCPScope = "auditable"
	// GlobalMCPUnauditable: the tool may merge global servers that Odea does not check.
	GlobalMCPUnauditable GlobalMCPScope = "unauditable"
)

func AllGlobalMCPScopes() []GlobalMCPScope {
	return []GlobalMCPScope{GlobalMCPIsolated, GlobalMCPAuditable, GlobalMCPUnauditable}
}

func (s GlobalMCPScope) Valid() bool {
	return slices.Contains(AllGlobalMCPScopes(), s)
}

// InstallationMCP is the MCP declaration of one tool installation, carried by
// PUT /api/v3/connector/installations and GET /api/v3/machines. It holds names
// only: never a URL, header, command, environment value or credential.
type InstallationMCP struct {
	ProjectMode        ProjectMCPMode `json:"project_mode"`
	GlobalScope        GlobalMCPScope `json:"global_scope"`
	DetectedGlobalMCPs []string       `json:"detected_global_mcps,omitempty"`
	// GlobalUnreadable: a global file of an auditable tool could not be read,
	// so the detected names are not the whole list.
	GlobalUnreadable bool `json:"global_unreadable,omitempty"`
}

func (m *InstallationMCP) Normalized() *InstallationMCP {
	if m == nil || !m.ProjectMode.Valid() || !m.GlobalScope.Valid() {
		return nil
	}
	out := &InstallationMCP{ProjectMode: m.ProjectMode, GlobalScope: m.GlobalScope}
	if m.GlobalScope == GlobalMCPAuditable {
		names := slices.Clone(m.DetectedGlobalMCPs)
		slices.Sort(names)
		out.DetectedGlobalMCPs = slices.Compact(names)
		out.GlobalUnreadable = m.GlobalUnreadable
	}
	return out
}
