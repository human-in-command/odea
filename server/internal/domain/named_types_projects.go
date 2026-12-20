package domain

// Closed lists of the project objects: sheets, drifts, alerts, pre-flight
// checks, machines and sheet authors.

// ProjectStatus is the lifecycle status of a project (repositories.status).
type ProjectStatus string

// Project statuses.
const (
	ProjectStatusActive   ProjectStatus = "active"
	ProjectStatusArchived ProjectStatus = "archived"
)

// AllProjectStatuses returns every project status.
func AllProjectStatuses() []ProjectStatus {
	return []ProjectStatus{ProjectStatusActive, ProjectStatusArchived}
}

// Valid reports whether s is one of the closed list.
func (s ProjectStatus) Valid() bool { return inList(s, AllProjectStatuses()) }

// DriftKind is the kind of a collector-reported repository drift.
type DriftKind string

// Drift kinds.
const (
	DriftKindSystemdUnit  DriftKind = "systemd_unit"
	DriftKindTimer        DriftKind = "timer"
	DriftKindK3sNamespace DriftKind = "k3s_namespace"
	DriftKindPort         DriftKind = "port"
	DriftKindDomain       DriftKind = "domain"
	DriftKindOther        DriftKind = "other"
)

// AllDriftKinds returns every drift kind.
func AllDriftKinds() []DriftKind {
	return []DriftKind{
		DriftKindSystemdUnit, DriftKindTimer, DriftKindK3sNamespace,
		DriftKindPort, DriftKindDomain, DriftKindOther,
	}
}

// Valid reports whether k is one of the closed list.
func (k DriftKind) Valid() bool { return inList(k, AllDriftKinds()) }

// RepositoryAlertKind is the kind of a repository sheet review alert.
type RepositoryAlertKind string

// Repository alert kinds.
const (
	RepositoryAlertKindDisputeUnanswered    RepositoryAlertKind = "dispute_unanswered"
	RepositoryAlertKindHumanVersionModified RepositoryAlertKind = "human_version_modified"
	RepositoryAlertKindConflictingEdits     RepositoryAlertKind = "conflicting_edits"
)

// AllRepositoryAlertKinds returns every repository alert kind.
func AllRepositoryAlertKinds() []RepositoryAlertKind {
	return []RepositoryAlertKind{
		RepositoryAlertKindDisputeUnanswered,
		RepositoryAlertKindHumanVersionModified,
		RepositoryAlertKindConflictingEdits,
	}
}

// Valid reports whether k is one of the closed list.
func (k RepositoryAlertKind) Valid() bool { return inList(k, AllRepositoryAlertKinds()) }

// PreflightIssueKind is the kind of a sheet pre-flight issue.
type PreflightIssueKind string

// Pre-flight issue kinds.
const (
	PreflightIssueKindAgentHandle     PreflightIssueKind = "agent_handle"
	PreflightIssueKindOtherRepository PreflightIssueKind = "other_repository"
	PreflightIssueKindRepositoryKey   PreflightIssueKind = "repository_key"
	PreflightIssueKindForgeHost       PreflightIssueKind = "forge_host"
	PreflightIssueKindMachineName     PreflightIssueKind = "machine_name"
	PreflightIssueKindIPAddress       PreflightIssueKind = "ip_address"
	PreflightIssueKindPort            PreflightIssueKind = "port"
	PreflightIssueKindPath            PreflightIssueKind = "path"
	PreflightIssueKindDomain          PreflightIssueKind = "domain"
)

// AllPreflightIssueKinds returns every pre-flight issue kind.
func AllPreflightIssueKinds() []PreflightIssueKind {
	return []PreflightIssueKind{
		PreflightIssueKindAgentHandle, PreflightIssueKindOtherRepository,
		PreflightIssueKindRepositoryKey, PreflightIssueKindForgeHost,
		PreflightIssueKindMachineName, PreflightIssueKindIPAddress,
		PreflightIssueKindPort, PreflightIssueKindPath, PreflightIssueKindDomain,
	}
}

// Valid reports whether k is one of the closed list.
func (k PreflightIssueKind) Valid() bool { return inList(k, AllPreflightIssueKinds()) }

// MachineKind is the kind of a machine (machines.kind).
type MachineKind string

// Machine kinds.
const (
	MachineKindMachine     MachineKind = "machine"
	MachineKindApplication MachineKind = "application"
)

// AllMachineKinds returns every machine kind.
func AllMachineKinds() []MachineKind {
	return []MachineKind{MachineKindMachine, MachineKindApplication}
}

// Valid reports whether k is one of the closed list.
func (k MachineKind) Valid() bool { return inList(k, AllMachineKinds()) }

// SheetAuthorKind is the author kind of a repository sheet version.
type SheetAuthorKind string

// Sheet author kinds.
const (
	SheetAuthorKindHuman  SheetAuthorKind = "human"
	SheetAuthorKindAgent  SheetAuthorKind = "agent"
	SheetAuthorKindImport SheetAuthorKind = "import"
)

// AllSheetAuthorKinds returns every sheet author kind.
func AllSheetAuthorKinds() []SheetAuthorKind {
	return []SheetAuthorKind{SheetAuthorKindHuman, SheetAuthorKindAgent, SheetAuthorKindImport}
}

// Valid reports whether k is one of the closed list.
func (k SheetAuthorKind) Valid() bool { return inList(k, AllSheetAuthorKinds()) }

// ThreadSheetState is the state of a repository sheet within a thread.
type ThreadSheetState string

// Thread sheet states.
const (
	ThreadSheetStateNotShowable ThreadSheetState = "not_showable"
	ThreadSheetStateHidden      ThreadSheetState = "hidden"
	ThreadSheetStateApproved    ThreadSheetState = "approved"
	ThreadSheetStatePending     ThreadSheetState = "pending"
)

// AllThreadSheetStates returns every thread sheet state.
func AllThreadSheetStates() []ThreadSheetState {
	return []ThreadSheetState{
		ThreadSheetStateNotShowable, ThreadSheetStateHidden,
		ThreadSheetStateApproved, ThreadSheetStatePending,
	}
}

// Valid reports whether s is one of the closed list.
func (s ThreadSheetState) Valid() bool { return inList(s, AllThreadSheetStates()) }

// GatewayAllowedAction is an action name listed in a guest view's allowed list.
type GatewayAllowedAction string

// Gateway allowed actions.
const (
	GatewayAllowedRead            GatewayAllowedAction = "read"
	GatewayAllowedWrite           GatewayAllowedAction = "write"
	GatewayAllowedAsk             GatewayAllowedAction = "ask"
	GatewayAllowedWait            GatewayAllowedAction = "wait"
	GatewayAllowedDepositDocument GatewayAllowedAction = "deposit a document"
)

// AllGatewayAllowedActions returns every gateway allowed action.
func AllGatewayAllowedActions() []GatewayAllowedAction {
	return []GatewayAllowedAction{
		GatewayAllowedRead,
		GatewayAllowedWrite,
		GatewayAllowedAsk,
		GatewayAllowedWait,
		GatewayAllowedDepositDocument,
	}
}

// Valid reports whether a is one of the closed list.
func (a GatewayAllowedAction) Valid() bool { return inList(a, AllGatewayAllowedActions()) }
