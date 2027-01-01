package contract

import (
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

type Registry interface{}

// Read once per round of sessions and passed to each resolution, not reread per session.
// nil: not opened yet.
type OpenableRegistry interface {
	OpenRegistry() Registry
	LocalSessionWithRegistry(ref SessionRef, registry Registry) (*LocalSession, *No)
}

type Hooks interface {
	Install(binary string) (string, error)
	Verify() (string, error)
	Remove() (string, error)
}

// Former event names (shim zcode demarrer) are rewritten at startup, only in hooks the tool owns: no hook added, no foreign entry touched.
type FormerHooks interface {
	RenameFormerHooks() (int, error)
}

// Runs only at the connector's startup (RepairHooks), never from a status command. Codex starts its daemon client here: it approves our hooks.
// Does not block.
type Joins interface {
	Join()
}

type InstallationCleanup interface {
	CleanInstallation() ([]string, error)
}

// Where a v1 skill may have stayed (Claude Code: ~/.claude/skills/agora); the installer removes it there.
// ZCode has none: its skills come from plugins.
type AgoraSkill interface {
	AgoraSkillDir() string
}

// Read only, never written: the connector reports the skills that describe the old Odea (perimes.Skills).
type SkillsRead interface {
	SkillDirs() []string
}

// Odea never lifts a limit of the tool here (permissions, sandbox, guards): the texts only say how to read its general instructions.
type ToolGaps interface {
	Gaps() []Gap
}

const (
	GapAlways   = "always"
	GapLaunched = "launched"
)

// Instruction and Reading are each bounded to 300 characters, the server's bound.
type Gap struct {
	Instruction string
	Reading     string
	When        string
}

// Removes only the old Odea hooks (command containing "agora", outside the Go hook shim), and only with the user's consent.
// OldHooks only reads.
type OldHooksCleaner interface {
	OldHooks() (file string, commands []string, err error)
	RemoveOldHooks() (string, error)
}

// Looked for at the known locations when the service's PATH does not find it.
type ExecutableName interface {
	ExecutableName() string
}

type Declared struct {
	SessionID int64
	Code      string
	Welcome   string
	Served    bool
	Wakeup    string
}

// cursor-agent -p fires no hook (measured on Windows): the connector declares its sessions itself.
// The signal never carries an Odea identity inherited from the environment.
type DeclaredByConnector interface {
	WireDeclaration(declare func(sig Signal) (Declared, error))
}

type SessionProofByConnector interface {
	WireSessionProof(read func(tool, key string, sid int64) string)
}

type WelcomeSheetByConnector interface {
	WireWelcomeSheet(read func(sid int64, short bool) (string, error))
}

// cursor-agent otherwise stops at "Workspace Trust Required": the connector passes it the owner's consent.
// A folder under a root confirmed in Odea counts as consent, as for Claude Code.
type TrustByConnector interface {
	WireTrust(judge func(folder string) bool)
}

const RefusalRepositoryNotApproved = "project not approved: enable it (odea install --review, or the Machines view)"

// claude-code and cursor-agent get their trust from the connector, and only in a repository ticked in Odea.
// Without a judge, no repository counts as ticked.
type RepositoryApproval interface {
	WireApproval(checked func(repo string) bool)
}

// Allowlist of global MCP servers (allowed_global_mcps in config.json). nil: key absent, auditing off; non-nil, even empty []string{}, enables it.
// With auditing on, a global MCP server outside the list refuses the launch.
type GlobalMCPPolicy interface {
	WireAllowedGlobalMCPs(allowed []string)
}

// Without it, the tool's installation declaration carries no mcp field.
type MCPDeclarer interface {
	MCPModes() (apiv3.ProjectMCPMode, apiv3.GlobalMCPScope)
	GlobalMCPFiles() []GlobalMCPFile
}

type GlobalMCPFile = mcpconf.GlobalFile

// When claude_stored_login_quota (config.json, true by default) is false, the tool must not call any remote endpoint with the stored login.
type StoredLoginQuotaPolicy interface {
	SetStoredLoginQuota(enabled bool)
}
