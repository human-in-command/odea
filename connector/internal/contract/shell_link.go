package contract

// ShellLink tells how a tool ties its shells to a session (#1641).
type ShellLink string

const (
	// ShellLinkProof: shells carry ODEA_SESSION_PROOF (default) (#1641).
	ShellLinkProof ShellLink = "proof"
	// ShellLinkToolVariable: multi-session process sets its own variable below its process (#1641).
	ShellLinkToolVariable ShellLink = "tool_variable"
	// ShellLinkNone: shared window sets neither proof nor per-session variable (#1641).
	ShellLinkNone ShellLink = "none"
)
