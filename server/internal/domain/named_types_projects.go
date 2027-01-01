package domain

import "odea/shared/apiv3"

type ProjectStatus = apiv3.ProjectStatus

const (
	ProjectStatusActive   = apiv3.ProjectStatusActive
	ProjectStatusArchived = apiv3.ProjectStatusArchived
)

type DriftKind = apiv3.DriftKind

const (
	DriftKindSystemdUnit  = apiv3.DriftKindSystemdUnit
	DriftKindTimer        = apiv3.DriftKindTimer
	DriftKindK3sNamespace = apiv3.DriftKindK3sNamespace
	DriftKindPort         = apiv3.DriftKindPort
	DriftKindDomain       = apiv3.DriftKindDomain
	DriftKindOther        = apiv3.DriftKindOther
)

type RepositoryAlertKind string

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

const (
	MachineKindMachine     = apiv3.MachineKindMachine
	MachineKindApplication = apiv3.MachineKindApplication
)

func AllMachineKinds() []MachineKind { return apiv3.AllMachineKinds() }

type SheetAuthorKind = apiv3.SheetAuthorKind

const (
	SheetAuthorKindHuman  = apiv3.SheetAuthorKindHuman
	SheetAuthorKindAgent  = apiv3.SheetAuthorKindAgent
	SheetAuthorKindImport = apiv3.SheetAuthorKindImport
)

type ThreadSheetState string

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

type GatewayAllowedAction string

const (
	GatewayAllowedRead            GatewayAllowedAction = "read"
	GatewayAllowedWrite           GatewayAllowedAction = "write"
	GatewayAllowedAsk             GatewayAllowedAction = "ask"
	GatewayAllowedWait            GatewayAllowedAction = "wait"
	GatewayAllowedDepositDocument GatewayAllowedAction = "deposit a document"
)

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
