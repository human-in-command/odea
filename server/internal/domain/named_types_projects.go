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

type RepositoryAlertKind string

// Repository alert kinds.
const (
	RepositoryAlertKindDisputeUnanswered    RepositoryAlertKind = "dispute_unanswered"
	RepositoryAlertKindHumanVersionModified RepositoryAlertKind = "human_version_modified"
	RepositoryAlertKindConflictingEdits     RepositoryAlertKind = "conflicting_edits"
)

func AllRepositoryAlertKinds() []RepositoryAlertKind {
	return []RepositoryAlertKind{
		RepositoryAlertKindDisputeUnanswered,
		RepositoryAlertKindHumanVersionModified,
		RepositoryAlertKindConflictingEdits,
	}
}

func (k RepositoryAlertKind) Valid() bool { return inList(k, AllRepositoryAlertKinds()) }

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

type MachineKind = apiv3.MachineKind

// Machine kinds.
const (
	MachineKindMachine     = apiv3.MachineKindMachine
	MachineKindApplication = apiv3.MachineKindApplication
)

func AllMachineKinds() []MachineKind { return apiv3.AllMachineKinds() }

type SheetAuthorKind = apiv3.SheetAuthorKind

// Sheet author kinds.
const (
	SheetAuthorKindHuman  = apiv3.SheetAuthorKindHuman
	SheetAuthorKindAgent  = apiv3.SheetAuthorKindAgent
	SheetAuthorKindImport = apiv3.SheetAuthorKindImport
)

type ThreadSheetState string

// Thread sheet states.
const (
	ThreadSheetStateNotShowable ThreadSheetState = "not_showable"
	ThreadSheetStateHidden      ThreadSheetState = "hidden"
	ThreadSheetStateApproved    ThreadSheetState = "approved"
	ThreadSheetStatePending     ThreadSheetState = "pending"
)

func AllThreadSheetStates() []ThreadSheetState {
	return []ThreadSheetState{
		ThreadSheetStateNotShowable, ThreadSheetStateHidden,
		ThreadSheetStateApproved, ThreadSheetStatePending,
	}
}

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

func (a GatewayAllowedAction) Valid() bool { return inList(a, AllGatewayAllowedActions()) }
