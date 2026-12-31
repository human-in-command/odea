package domain

import "odea/shared/apiv3"

type ChoiceKind string

const (
	ChoiceKindGlobalMCP     ChoiceKind = "global_mcp"
	ChoiceKindRepository    ChoiceKind = "repository"
	ChoiceKindRepositoryZdr ChoiceKind = "repository_zdr"
	ChoiceKindRoot          ChoiceKind = "root"
	ChoiceKindTool          ChoiceKind = "tool"
	ChoiceKindToolAccount   ChoiceKind = "tool_account"
	ChoiceKindTrustedRoot   ChoiceKind = "trusted_root"
)

func AllChoiceKinds() []ChoiceKind {
	return []ChoiceKind{
		ChoiceKindGlobalMCP,
		ChoiceKindRepository,
		ChoiceKindRepositoryZdr,
		ChoiceKindRoot,
		ChoiceKindTool,
		ChoiceKindToolAccount,
		ChoiceKindTrustedRoot,
	}
}

func (k ChoiceKind) Valid() bool { return inList(k, AllChoiceKinds()) }

type ChoiceState = apiv3.ChoiceState

type ConnectorAckCode = apiv3.ConnectorAckCode

const (
	ConnectorAckForeignMachine = apiv3.ConnectorAckForeignMachine
	ConnectorAckSessionEnded   = apiv3.ConnectorAckSessionEnded
	ConnectorAckUnknown        = apiv3.ConnectorAckUnknown
)

func AllConnectorAckCodes() []ConnectorAckCode { return apiv3.AllConnectorAckCodes() }

type DeliveryAckCode = apiv3.DeliveryAckCode

const (
	DeliveryAckFutureCursor  = apiv3.DeliveryAckFutureCursor
	DeliveryAckInvalidCursor = apiv3.DeliveryAckInvalidCursor
	DeliveryAckSessionEnded  = apiv3.DeliveryAckSessionEnded
	DeliveryAckUnknown       = apiv3.DeliveryAckUnknown
)

func AllDeliveryAckCodes() []DeliveryAckCode { return apiv3.AllDeliveryAckCodes() }

type WaitRejectedCode = apiv3.WaitRejectedCode

const (
	WaitRejectedInvalidCursor = apiv3.WaitRejectedInvalidCursor
	WaitRejectedNotClaimed    = apiv3.WaitRejectedNotClaimed
	WaitRejectedSessionEnded  = apiv3.WaitRejectedSessionEnded
	WaitRejectedUnknown       = apiv3.WaitRejectedUnknown
)

func AllWaitRejectedCodes() []WaitRejectedCode { return apiv3.AllWaitRejectedCodes() }

type PermissionDecision = apiv3.PermissionDecision

const (
	PermissionDecisionAllow = apiv3.PermissionDecisionAllow
	PermissionDecisionDeny  = apiv3.PermissionDecisionDeny
)

type Deliverer = apiv3.Deliverer

const (
	DelivererConnector = apiv3.DelivererConnector
)

type HealthStatus string

const (
	HealthStatusOK       HealthStatus = "ok"
	HealthStatusDegraded HealthStatus = "degraded"
)

func AllHealthStatuses() []HealthStatus {
	return []HealthStatus{HealthStatusOK, HealthStatusDegraded}
}

func (s HealthStatus) Valid() bool { return inList(s, AllHealthStatuses()) }

type LaunchModelSource = apiv3.LaunchModelSource

const (
	LaunchModelSourceOdea        = apiv3.LaunchModelSourceOdea
	LaunchModelSourceArbitration = apiv3.LaunchModelSourceArbitration
	LaunchModelSourceRequested   = apiv3.LaunchModelSourceRequested
	LaunchModelSourceTool        = apiv3.LaunchModelSourceTool
)

type QuotaForecastVerdict = apiv3.QuotaForecastVerdict

const (
	QuotaForecastVerdictFull          = apiv3.QuotaForecastVerdictFull
	QuotaForecastVerdictRunsOut       = apiv3.QuotaForecastVerdictRunsOut
	QuotaForecastVerdictLikelyRunsOut = apiv3.QuotaForecastVerdictLikelyRunsOut
	QuotaForecastVerdictLikelyHolds   = apiv3.QuotaForecastVerdictLikelyHolds
	QuotaForecastVerdictHolds         = apiv3.QuotaForecastVerdictHolds
	QuotaForecastVerdictUnknown       = apiv3.QuotaForecastVerdictUnknown
)

type CognitiveLevel = apiv3.CognitiveLevel

const (
	CognitiveLevelBasic    = apiv3.CognitiveLevelBasic
	CognitiveLevelStandard = apiv3.CognitiveLevelStandard
	CognitiveLevelAdvanced = apiv3.CognitiveLevelAdvanced
	CognitiveLevelExpert   = apiv3.CognitiveLevelExpert
	CognitiveLevelMax      = apiv3.CognitiveLevelMax
)

func AllCognitiveLevels() []CognitiveLevel {
	return apiv3.AllCognitiveLevels()
}

type SessionEndMode string

const (
	SessionEndModeNone     SessionEndMode = "none"
	SessionEndModeOdeaOnly SessionEndMode = "odea_only"
	SessionEndModeProcess  SessionEndMode = "process"
)

func AllSessionEndModes() []SessionEndMode {
	return []SessionEndMode{
		SessionEndModeNone, SessionEndModeOdeaOnly, SessionEndModeProcess,
	}
}

func (m SessionEndMode) Valid() bool { return inList(m, AllSessionEndModes()) }

type SessionEndReasonCode string

const (
	SessionEndReasonSessionEnded       SessionEndReasonCode = "session_ended"
	SessionEndReasonSessionAsleep      SessionEndReasonCode = "session_asleep"
	SessionEndReasonSessionSpawned     SessionEndReasonCode = "session_spawned"
	SessionEndReasonProcessExternal    SessionEndReasonCode = "process_external"
	SessionEndReasonProcessNotWakeable SessionEndReasonCode = "process_not_wakeable"
)

func AllSessionEndReasonCodes() []SessionEndReasonCode {
	return []SessionEndReasonCode{
		SessionEndReasonSessionEnded, SessionEndReasonSessionAsleep,
		SessionEndReasonSessionSpawned, SessionEndReasonProcessExternal,
		SessionEndReasonProcessNotWakeable,
	}
}

func (c SessionEndReasonCode) Valid() bool { return inList(c, AllSessionEndReasonCodes()) }

type InstallationAccountStatus = apiv3.InstallationAccountStatus

const (
	InstallationAccountStatusReady   = apiv3.InstallationAccountStatusReady
	InstallationAccountStatusBusy    = apiv3.InstallationAccountStatusBusy
	InstallationAccountStatusOffline = apiv3.InstallationAccountStatusOffline
)

type DeliveryItemKind = apiv3.DeliveryItemKind

const (
	DeliveryItemKindBreadcrumb = apiv3.DeliveryItemKindBreadcrumb
	DeliveryItemKindMessage    = apiv3.DeliveryItemKindMessage
)

type EffectiveWakeMode = apiv3.EffectiveWakeMode

const (
	EffectiveWakeModePush      = apiv3.EffectiveWakeModePush
	EffectiveWakeModePoll      = apiv3.EffectiveWakeModePoll
	EffectiveWakeModeOnMessage = apiv3.EffectiveWakeModeOnMessage
)

// Values must match the tool_connections.state CHECK constraint.
type ToolConnectionState string

const (
	ToolConnectionStateConnected    ToolConnectionState = "connected"
	ToolConnectionStateDisconnected ToolConnectionState = "disconnected"
	ToolConnectionStateUnknown      ToolConnectionState = "unknown"
	ToolConnectionStateDegraded     ToolConnectionState = "degraded"
)

func AllToolConnectionStates() []ToolConnectionState {
	return []ToolConnectionState{
		ToolConnectionStateConnected,
		ToolConnectionStateDisconnected,
		ToolConnectionStateUnknown,
		ToolConnectionStateDegraded,
	}
}

func (s ToolConnectionState) Valid() bool { return inList(s, AllToolConnectionStates()) }

type EnrollmentKind = apiv3.EnrollmentKind

const (
	EnrollmentKindMachine     = apiv3.EnrollmentKindMachine
	EnrollmentKindApplication = apiv3.EnrollmentKindApplication
)

type AgentFeedbackStatus = apiv3.AgentFeedbackStatus

const (
	AgentFeedbackStatusOpen     = apiv3.AgentFeedbackStatusOpen
	AgentFeedbackStatusTriaged  = apiv3.AgentFeedbackStatusTriaged
	AgentFeedbackStatusResolved = apiv3.AgentFeedbackStatusResolved
	AgentFeedbackStatusWontfix  = apiv3.AgentFeedbackStatusWontfix
)

type ArbitrationKind string

const (
	ArbitrationKindSpawn    ArbitrationKind = "spawn"
	ArbitrationKindHandoff  ArbitrationKind = "handoff"
	ArbitrationKindRelaunch ArbitrationKind = "relaunch"
)

func AllArbitrationKinds() []ArbitrationKind {
	return []ArbitrationKind{
		ArbitrationKindSpawn,
		ArbitrationKindHandoff,
		ArbitrationKindRelaunch,
	}
}

func (k ArbitrationKind) Valid() bool { return inList(k, AllArbitrationKinds()) }

type NetworkLinkKind string

const (
	NetworkLinkKindRuns         NetworkLinkKind = "runs"
	NetworkLinkKindParticipates NetworkLinkKind = "participates"
)

func AllNetworkLinkKinds() []NetworkLinkKind {
	return []NetworkLinkKind{
		NetworkLinkKindRuns,
		NetworkLinkKindParticipates,
	}
}

func (k NetworkLinkKind) Valid() bool { return inList(k, AllNetworkLinkKinds()) }
