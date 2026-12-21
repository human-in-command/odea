package domain

import "odea/shared/apiv3"

// Closed lists of the project objects: sheets, drifts, alerts, pre-flight
// checks, machines and sheet authors.

// ProjectStatus aliases apiv3.ProjectStatus so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ProjectStatus = apiv3.ProjectStatus

// Project statuses.
const (
	ProjectStatusActive   = apiv3.ProjectStatusActive
	ProjectStatusArchived = apiv3.ProjectStatusArchived
)

// DriftKind aliases apiv3.DriftKind.
type DriftKind = apiv3.DriftKind

// Drift kinds.
const (
	DriftKindSystemdUnit  = apiv3.DriftKindSystemdUnit
	DriftKindTimer        = apiv3.DriftKindTimer
	DriftKindK3sNamespace = apiv3.DriftKindK3sNamespace
	DriftKindPort         = apiv3.DriftKindPort
	DriftKindDomain       = apiv3.DriftKindDomain
	DriftKindOther        = apiv3.DriftKindOther
)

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

// PreflightIssueKind aliases apiv3.PreflightIssueKind.
type PreflightIssueKind = apiv3.PreflightIssueKind

// Pre-flight issue kinds.
const (
	PreflightIssueKindAgentHandle     = apiv3.PreflightIssueKindAgentHandle
	PreflightIssueKindOtherRepository = apiv3.PreflightIssueKindOtherRepository
	PreflightIssueKindRepositoryKey   = apiv3.PreflightIssueKindRepositoryKey
	PreflightIssueKindForgeHost       = apiv3.PreflightIssueKindForgeHost
	PreflightIssueKindMachineName     = apiv3.PreflightIssueKindMachineName
	PreflightIssueKindIPAddress       = apiv3.PreflightIssueKindIPAddress
	PreflightIssueKindPort            = apiv3.PreflightIssueKindPort
	PreflightIssueKindPath            = apiv3.PreflightIssueKindPath
	PreflightIssueKindDomain          = apiv3.PreflightIssueKindDomain
)

// MachineKind aliases apiv3.MachineKind.
type MachineKind = apiv3.MachineKind

// Machine kinds.
const (
	MachineKindMachine     = apiv3.MachineKindMachine
	MachineKindApplication = apiv3.MachineKindApplication
)

// AllMachineKinds returns every machine kind.
func AllMachineKinds() []MachineKind { return apiv3.AllMachineKinds() }

// SheetAuthorKind aliases apiv3.SheetAuthorKind.
type SheetAuthorKind = apiv3.SheetAuthorKind

// Sheet author kinds.
const (
	SheetAuthorKindHuman  = apiv3.SheetAuthorKindHuman
	SheetAuthorKindAgent  = apiv3.SheetAuthorKindAgent
	SheetAuthorKindImport = apiv3.SheetAuthorKindImport
)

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
