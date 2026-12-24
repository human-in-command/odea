package domain

import "odea/shared/apiv3"

type ChoiceKind string

// Choice kinds.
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

// ChoiceState aliases apiv3.ChoiceState so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ChoiceState = apiv3.ChoiceState

// ConnectorAckCode aliases apiv3.ConnectorAckCode so domain, app, and httpapi
// share the closed list defined once in shared/apiv3.
type ConnectorAckCode = apiv3.ConnectorAckCode

// Connector acknowledgment rejection codes.
const (
	ConnectorAckForeignMachine = apiv3.ConnectorAckForeignMachine
	ConnectorAckSessionEnded   = apiv3.ConnectorAckSessionEnded
	ConnectorAckUnknown        = apiv3.ConnectorAckUnknown
)

func AllConnectorAckCodes() []ConnectorAckCode { return apiv3.AllConnectorAckCodes() }

// DeliveryAckCode aliases apiv3.DeliveryAckCode so domain, app, and httpapi
// share the closed list defined once in shared/apiv3.
type DeliveryAckCode = apiv3.DeliveryAckCode

// Delivery acknowledgment rejection codes.
const (
	DeliveryAckFutureCursor  = apiv3.DeliveryAckFutureCursor
	DeliveryAckInvalidCursor = apiv3.DeliveryAckInvalidCursor
	DeliveryAckSessionEnded  = apiv3.DeliveryAckSessionEnded
	DeliveryAckUnknown       = apiv3.DeliveryAckUnknown
)

func AllDeliveryAckCodes() []DeliveryAckCode { return apiv3.AllDeliveryAckCodes() }

// WaitRejectedCode aliases apiv3.WaitRejectedCode so domain, app, and httpapi
// share the closed list defined once in shared/apiv3.
type WaitRejectedCode = apiv3.WaitRejectedCode

// Wait rejection codes.
const (
	WaitRejectedInvalidCursor = apiv3.WaitRejectedInvalidCursor
	WaitRejectedNotClaimed    = apiv3.WaitRejectedNotClaimed
	WaitRejectedSessionEnded  = apiv3.WaitRejectedSessionEnded
	WaitRejectedUnknown       = apiv3.WaitRejectedUnknown
)

func AllWaitRejectedCodes() []WaitRejectedCode { return apiv3.AllWaitRejectedCodes() }

// PermissionDecision aliases apiv3.PermissionDecision so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type PermissionDecision = apiv3.PermissionDecision

// Permission decisions.
const (
	PermissionDecisionAllow = apiv3.PermissionDecisionAllow
	PermissionDecisionDeny  = apiv3.PermissionDecisionDeny
)

// Deliverer aliases apiv3.Deliverer so domain and httpapi share the closed list
// defined once in shared/apiv3.
type Deliverer = apiv3.Deliverer

// Deliverers.
const (
	DelivererConnector = apiv3.DelivererConnector
)

type HealthStatus string

// Health statuses.
const (
	HealthStatusOK       HealthStatus = "ok"
	HealthStatusDegraded HealthStatus = "degraded"
)

func AllHealthStatuses() []HealthStatus {
	return []HealthStatus{HealthStatusOK, HealthStatusDegraded}
}

func (s HealthStatus) Valid() bool { return inList(s, AllHealthStatuses()) }

// LaunchModelSource aliases apiv3.LaunchModelSource so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type LaunchModelSource = apiv3.LaunchModelSource

// Launch model sources.
const (
	LaunchModelSourceOdea        = apiv3.LaunchModelSourceOdea
	LaunchModelSourceArbitration = apiv3.LaunchModelSourceArbitration
	LaunchModelSourceRequested   = apiv3.LaunchModelSourceRequested
	LaunchModelSourceTool        = apiv3.LaunchModelSourceTool
)

// QuotaForecastVerdict aliases apiv3.QuotaForecastVerdict so domain, httpapi,
// and connector share the closed list defined once in shared/apiv3.
type QuotaForecastVerdict = apiv3.QuotaForecastVerdict

// Quota forecast verdicts.
const (
	QuotaForecastVerdictFull          = apiv3.QuotaForecastVerdictFull
	QuotaForecastVerdictRunsOut       = apiv3.QuotaForecastVerdictRunsOut
	QuotaForecastVerdictLikelyRunsOut = apiv3.QuotaForecastVerdictLikelyRunsOut
	QuotaForecastVerdictLikelyHolds   = apiv3.QuotaForecastVerdictLikelyHolds
	QuotaForecastVerdictHolds         = apiv3.QuotaForecastVerdictHolds
	QuotaForecastVerdictUnknown       = apiv3.QuotaForecastVerdictUnknown
)

// CognitiveLevel aliases apiv3.CognitiveLevel so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type CognitiveLevel = apiv3.CognitiveLevel

// Cognitive levels.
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

// Session end modes.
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

// SessionEndReasonCode is why a session can or cannot end from the sessions list.
type SessionEndReasonCode string

// Session end reason codes.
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

// InstallationAccountStatus aliases apiv3.InstallationAccountStatus so domain,
// httpapi, and connector share the closed list defined once in shared/apiv3.
type InstallationAccountStatus = apiv3.InstallationAccountStatus

// Installation account statuses.
const (
	InstallationAccountStatusReady   = apiv3.InstallationAccountStatusReady
	InstallationAccountStatusBusy    = apiv3.InstallationAccountStatusBusy
	InstallationAccountStatusOffline = apiv3.InstallationAccountStatusOffline
)

// DeliveryItemKind aliases apiv3.DeliveryItemKind so domain and httpapi share
// the closed list defined once in shared/apiv3.
type DeliveryItemKind = apiv3.DeliveryItemKind

// Delivery item kinds.
const (
	DeliveryItemKindBreadcrumb = apiv3.DeliveryItemKindBreadcrumb
	DeliveryItemKindMessage    = apiv3.DeliveryItemKindMessage
)

// EffectiveWakeMode aliases apiv3.EffectiveWakeMode so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type EffectiveWakeMode = apiv3.EffectiveWakeMode

// Effective wake modes.
const (
	EffectiveWakeModePush      = apiv3.EffectiveWakeModePush
	EffectiveWakeModePoll      = apiv3.EffectiveWakeModePoll
	EffectiveWakeModeOnMessage = apiv3.EffectiveWakeModeOnMessage
)

// ToolConnectionState is the state of a connector tool connection
// (tool_connections.state CHECK).
type ToolConnectionState string

// Tool connection states.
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

// EnrollmentKind aliases apiv3.EnrollmentKind so domain and httpapi share the
// closed list defined once in shared/apiv3.
type EnrollmentKind = apiv3.EnrollmentKind

// Enrollment kinds.
const (
	EnrollmentKindMachine     = apiv3.EnrollmentKindMachine
	EnrollmentKindApplication = apiv3.EnrollmentKindApplication
)

// AgentFeedbackStatus aliases apiv3.AgentFeedbackStatus so domain, httpapi,
// and connector share the closed list defined once in shared/apiv3.
type AgentFeedbackStatus = apiv3.AgentFeedbackStatus

// Agent feedback statuses.
const (
	AgentFeedbackStatusOpen     = apiv3.AgentFeedbackStatusOpen
	AgentFeedbackStatusTriaged  = apiv3.AgentFeedbackStatusTriaged
	AgentFeedbackStatusResolved = apiv3.AgentFeedbackStatusResolved
	AgentFeedbackStatusWontfix  = apiv3.AgentFeedbackStatusWontfix
)

type ArbitrationKind string

// Arbitration kinds.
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

// Network link kinds.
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
