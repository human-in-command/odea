package domain

// ActionState is the state of a connector action (actions.state).
type ActionState string

// AllActionStates returns every action state.
func AllActionStates() []ActionState {
	return []ActionState{
		ActionStateRequested, ActionStateRejected, ActionStateInProgress,
		ActionStateDone, ActionStateFailed, ActionStateCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s ActionState) Valid() bool { return inList(s, AllActionStates()) }

// HandoffState is the state of a session handoff (handoffs.state).
type HandoffState string

// AllHandoffStates returns every handoff state.
func AllHandoffStates() []HandoffState {
	return []HandoffState{
		HandoffStateNote, HandoffStateLaunch, HandoffStateHibernated,
		HandoffStateDone, HandoffStateAbandoned,
	}
}

// Valid reports whether s is one of the closed list.
func (s HandoffState) Valid() bool { return inList(s, AllHandoffStates()) }

// HandoffTrigger is what started a handoff (handoffs.trigger_kind).
type HandoffTrigger string

// AllHandoffTriggers returns every handoff trigger.
func AllHandoffTriggers() []HandoffTrigger {
	return []HandoffTrigger{HandoffTriggerManual, HandoffTriggerAuto, HandoffTriggerHibernate}
}

// Valid reports whether t is one of the closed list.
func (t HandoffTrigger) Valid() bool { return inList(t, AllHandoffTriggers()) }

// HandoffReturnState is the successor return state of a completed handoff.
type HandoffReturnState string

// AllHandoffReturnStates returns every handoff return state.
func AllHandoffReturnStates() []HandoffReturnState {
	return []HandoffReturnState{
		HandoffReturnReturned,
		HandoffReturnExpected,
		HandoffReturnSilent,
	}
}

// Valid reports whether s is one of the closed list.
func (s HandoffReturnState) Valid() bool { return inList(s, AllHandoffReturnStates()) }

// PermissionRequestState is the lifecycle state of a permission wait request.
type PermissionRequestState string

// Permission request states.
const (
	PermissionRequestStateOpen              PermissionRequestState = "open"
	PermissionRequestStateAllowed           PermissionRequestState = "allowed"
	PermissionRequestStateDenied            PermissionRequestState = "denied"
	PermissionRequestStateExpired           PermissionRequestState = "expired"
	PermissionRequestStateAnsweredElsewhere PermissionRequestState = "answered_elsewhere"
	PermissionRequestStateWithdrawn         PermissionRequestState = "withdrawn"
	PermissionRequestStateCancelled         PermissionRequestState = "cancelled"
)

// AllPermissionRequestStates returns every permission request state.
func AllPermissionRequestStates() []PermissionRequestState {
	return []PermissionRequestState{
		PermissionRequestStateOpen,
		PermissionRequestStateAllowed,
		PermissionRequestStateDenied,
		PermissionRequestStateExpired,
		PermissionRequestStateAnsweredElsewhere,
		PermissionRequestStateWithdrawn,
		PermissionRequestStateCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s PermissionRequestState) Valid() bool { return inList(s, AllPermissionRequestStates()) }

// PulseState is the live activity state reported by a connector pulse.
type PulseState string

// Pulse states.
const (
	PulseStateAliveIdle PulseState = "alive_idle"
	PulseStateAliveBusy PulseState = "alive_busy"
)

// AllPulseStates returns every connector pulse state.
func AllPulseStates() []PulseState {
	return []PulseState{PulseStateAliveIdle, PulseStateAliveBusy}
}

// Valid reports whether s is one of the closed list.
func (s PulseState) Valid() bool { return inList(s, AllPulseStates()) }

// CompatStatus is the compatibility status of an observed tool version.
type CompatStatus string

// AllCompatStatuses returns every installation compatibility status.
func AllCompatStatuses() []CompatStatus {
	return []CompatStatus{
		CompatStatusSupported,
		CompatStatusUntestedNewer,
		CompatStatusUnsupportedOlder,
		CompatStatusUnknown,
	}
}

// Valid reports whether s is one of the closed list.
func (s CompatStatus) Valid() bool { return inList(s, AllCompatStatuses()) }

// QuotaReliability is the reliability level of a quota window reading.
type QuotaReliability string

// Assumed reliability value (official and observed live in free_backoff.go).
const QuotaReliabilityAssumed = "assumed"

// AllQuotaReliabilities returns every quota reliability level.
func AllQuotaReliabilities() []QuotaReliability {
	return []QuotaReliability{
		QuotaReliabilityOfficial,
		QuotaReliabilityObserved,
		QuotaReliabilityAssumed,
	}
}

// Valid reports whether r is one of the closed list.
func (r QuotaReliability) Valid() bool { return inList(r, AllQuotaReliabilities()) }

// ReconnectStep is the step of an interactive tool reconnection flow.
type ReconnectStep string

// Reconnect flow steps.
const (
	ReconnectStepLink      = "link"
	ReconnectStepCode      = "code"
	ReconnectStepDone      = "done"
	ReconnectStepFailed    = "failed"
	ReconnectStepExpired   = "expired"
	ReconnectStepCancelled = "cancelled"
)

// AllReconnectSteps returns every reconnect flow step.
func AllReconnectSteps() []ReconnectStep {
	return []ReconnectStep{
		ReconnectStepLink,
		ReconnectStepCode,
		ReconnectStepDone,
		ReconnectStepFailed,
		ReconnectStepExpired,
		ReconnectStepCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s ReconnectStep) Valid() bool { return inList(s, AllReconnectSteps()) }

// ChoiceKind is the kind of a machine configuration choice.
type ChoiceKind string

// Choice kinds beyond the untyped constants in zdr.go.
const (
	ChoiceKindTool        ChoiceKind = "tool"
	ChoiceKindToolAccount ChoiceKind = "tool_account"
)

// AllChoiceKinds returns every choice kind.
func AllChoiceKinds() []ChoiceKind {
	return []ChoiceKind{
		ChoiceKindRepository,
		ChoiceKindRoot,
		ChoiceKindTool,
		ChoiceKindToolAccount,
		ChoiceKindTrustedRoot,
	}
}

// Valid reports whether k is one of the closed list.
func (k ChoiceKind) Valid() bool { return inList(k, AllChoiceKinds()) }

// ChoiceState is the operator decision on a machine configuration item.
type ChoiceState string

// AllChoiceStates returns every choice state.
func AllChoiceStates() []ChoiceState {
	return []ChoiceState{ChoiceStateConfirmed, ChoiceStateExcluded}
}

// Valid reports whether s is one of the closed list.
func (s ChoiceState) Valid() bool { return inList(s, AllChoiceStates()) }

// ConnectorAckCode is the rejection reason code for a connector metrics/activity entry.
type ConnectorAckCode string

// Connector acknowledgment rejection codes.
const (
	ConnectorAckCapabilityNotForConnector ConnectorAckCode = "capability_not_for_connector"
	ConnectorAckCapabilityUndeclared      ConnectorAckCode = "capability_undeclared"
	ConnectorAckEmptyReport               ConnectorAckCode = "empty_report"
	ConnectorAckInvalidField              ConnectorAckCode = "invalid_field"
	ConnectorAckOtherMachine              ConnectorAckCode = "other_machine"
	ConnectorAckSessionEnded              ConnectorAckCode = "session_ended"
	ConnectorAckToolExcluded              ConnectorAckCode = "tool_excluded"
	ConnectorAckUnknownSession            ConnectorAckCode = "unknown_session"
)

// AllConnectorAckCodes returns every connector acknowledgment rejection code.
func AllConnectorAckCodes() []ConnectorAckCode {
	return []ConnectorAckCode{
		ConnectorAckCapabilityNotForConnector,
		ConnectorAckCapabilityUndeclared,
		ConnectorAckEmptyReport,
		ConnectorAckInvalidField,
		ConnectorAckOtherMachine,
		ConnectorAckSessionEnded,
		ConnectorAckToolExcluded,
		ConnectorAckUnknownSession,
	}
}

// Valid reports whether c is one of the closed list.
func (c ConnectorAckCode) Valid() bool { return inList(c, AllConnectorAckCodes()) }

// WaitRejectedCode is the reason a connector wait rejected a session cursor.
type WaitRejectedCode string

// Wait rejection codes.
const (
	WaitRejectedEnded         WaitRejectedCode = "ended"
	WaitRejectedFutureCursor  WaitRejectedCode = "future_cursor"
	WaitRejectedInvalidCursor WaitRejectedCode = "invalid_cursor"
	WaitRejectedUnclaimed     WaitRejectedCode = "unclaimed"
	WaitRejectedUnknown       WaitRejectedCode = "unknown"
)

// AllWaitRejectedCodes returns every wait rejection code.
func AllWaitRejectedCodes() []WaitRejectedCode {
	return []WaitRejectedCode{
		WaitRejectedEnded,
		WaitRejectedFutureCursor,
		WaitRejectedInvalidCursor,
		WaitRejectedUnclaimed,
		WaitRejectedUnknown,
	}
}

// Valid reports whether c is one of the closed list.
func (c WaitRejectedCode) Valid() bool { return inList(c, AllWaitRejectedCodes()) }

// PermissionDecision is the owner decision recorded on a permission request.
type PermissionDecision string

// Permission decisions.
const (
	PermissionDecisionAllow PermissionDecision = "allow"
	PermissionDecisionDeny  PermissionDecision = "deny"
)

// AllPermissionDecisions returns every permission decision.
func AllPermissionDecisions() []PermissionDecision {
	return []PermissionDecision{PermissionDecisionAllow, PermissionDecisionDeny}
}

// Valid reports whether d is one of the closed list.
func (d PermissionDecision) Valid() bool { return inList(d, AllPermissionDecisions()) }

// Deliverer is the connector that holds delivery of a session.
type Deliverer string

// Deliverers.
const (
	DelivererConnector Deliverer = "connector"
)

// AllDeliverers returns every deliverer.
func AllDeliverers() []Deliverer { return []Deliverer{DelivererConnector} }

// Valid reports whether d is one of the closed list.
func (d Deliverer) Valid() bool { return inList(d, AllDeliverers()) }

// ModelRole is the role of a model in the UI model selection.
type ModelRole string

// Model roles.
const (
	ModelRoleAgent       ModelRole = "agent"
	ModelRoleCoordinator ModelRole = "coordinator"
	ModelRoleExpert      ModelRole = "expert"
	ModelRoleHelper      ModelRole = "helper"
	ModelRoleNoOneElse   ModelRole = "no one else"
)

// AllModelRoles returns every model role.
func AllModelRoles() []ModelRole {
	return []ModelRole{
		ModelRoleAgent,
		ModelRoleCoordinator,
		ModelRoleExpert,
		ModelRoleHelper,
		ModelRoleNoOneElse,
	}
}

// Valid reports whether r is one of the closed list.
func (r ModelRole) Valid() bool { return inList(r, AllModelRoles()) }

// HealthStatus is the overall status reported by GET /api/v3/health.
type HealthStatus string

// Health statuses.
const (
	HealthStatusOK       HealthStatus = "ok"
	HealthStatusDegraded HealthStatus = "degraded"
)

// AllHealthStatuses returns every health status.
func AllHealthStatuses() []HealthStatus {
	return []HealthStatus{HealthStatusOK, HealthStatusDegraded}
}

// Valid reports whether s is one of the closed list.
func (s HealthStatus) Valid() bool { return inList(s, AllHealthStatuses()) }

// LaunchModelSource is how a launched session's model was chosen.
type LaunchModelSource string

// Launch model sources.
const (
	LaunchModelSourceAgora       LaunchModelSource = "agora"
	LaunchModelSourceArbitration LaunchModelSource = "arbitration"
	LaunchModelSourceRequested   LaunchModelSource = "requested"
	LaunchModelSourceTool        LaunchModelSource = "tool"
)

// AllLaunchModelSources returns every launch model source.
func AllLaunchModelSources() []LaunchModelSource {
	return []LaunchModelSource{
		LaunchModelSourceAgora, LaunchModelSourceArbitration, LaunchModelSourceRequested, LaunchModelSourceTool,
	}
}

// Valid reports whether s is one of the closed list.
func (s LaunchModelSource) Valid() bool { return inList(s, AllLaunchModelSources()) }

// QuotaForecastVerdict is the verdict of a quota forecast.
type QuotaForecastVerdict string

// Quota forecast verdicts.
const (
	QuotaForecastVerdictFull          QuotaForecastVerdict = QuotaFull
	QuotaForecastVerdictRunsOut       QuotaForecastVerdict = QuotaRunsOut
	QuotaForecastVerdictLikelyRunsOut QuotaForecastVerdict = QuotaLikelyRunsOut
	QuotaForecastVerdictLikelyHolds   QuotaForecastVerdict = QuotaLikelyHolds
	QuotaForecastVerdictHolds         QuotaForecastVerdict = QuotaHolds
	QuotaForecastVerdictUnknown       QuotaForecastVerdict = QuotaUnknown
)

// AllQuotaForecastVerdicts returns every quota forecast verdict.
func AllQuotaForecastVerdicts() []QuotaForecastVerdict {
	return []QuotaForecastVerdict{
		QuotaForecastVerdictFull, QuotaForecastVerdictRunsOut, QuotaForecastVerdictLikelyRunsOut,
		QuotaForecastVerdictLikelyHolds, QuotaForecastVerdictHolds, QuotaForecastVerdictUnknown,
	}
}

// Valid reports whether v is one of the closed list.
func (v QuotaForecastVerdict) Valid() bool { return inList(v, AllQuotaForecastVerdicts()) }

// CognitiveLevel is a launch intelligence tier slug (LevelRoles). An empty
// value means no level was resolved; unknown stored values are kept as-is.
type CognitiveLevel string

// Cognitive levels.
const (
	CognitiveLevelBasic    CognitiveLevel = "basic"
	CognitiveLevelStandard CognitiveLevel = "standard"
	CognitiveLevelAdvanced CognitiveLevel = "advanced"
	CognitiveLevelExpert   CognitiveLevel = "expert"
	CognitiveLevelMax      CognitiveLevel = "max"
)

// AllCognitiveLevels returns every cognitive level.
func AllCognitiveLevels() []CognitiveLevel {
	return []CognitiveLevel{
		CognitiveLevelBasic, CognitiveLevelStandard, CognitiveLevelAdvanced,
		CognitiveLevelExpert, CognitiveLevelMax,
	}
}

// Valid reports whether l is one of the closed list.
func (l CognitiveLevel) Valid() bool { return inList(l, AllCognitiveLevels()) }

// SessionEndMode is how ending a session from the sessions list would proceed.
type SessionEndMode string

// Session end modes.
const (
	SessionEndModeNone      SessionEndMode = "none"
	SessionEndModeAgoraOnly SessionEndMode = "agora_only"
	SessionEndModeProcess   SessionEndMode = "process"
)

// AllSessionEndModes returns every session end mode.
func AllSessionEndModes() []SessionEndMode {
	return []SessionEndMode{
		SessionEndModeNone, SessionEndModeAgoraOnly, SessionEndModeProcess,
	}
}

// Valid reports whether m is one of the closed list.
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

// AllSessionEndReasonCodes returns every session end reason code.
func AllSessionEndReasonCodes() []SessionEndReasonCode {
	return []SessionEndReasonCode{
		SessionEndReasonSessionEnded, SessionEndReasonSessionAsleep,
		SessionEndReasonSessionSpawned, SessionEndReasonProcessExternal,
		SessionEndReasonProcessNotWakeable,
	}
}

// Valid reports whether c is one of the closed list.
func (c SessionEndReasonCode) Valid() bool { return inList(c, AllSessionEndReasonCodes()) }

// InstallationAccountStatus is the operational status of an account bound to
// an installation (installation_accounts.status).
type InstallationAccountStatus string

// Installation account statuses.
const (
	InstallationAccountStatusReady   InstallationAccountStatus = "ready"
	InstallationAccountStatusBusy    InstallationAccountStatus = "busy"
	InstallationAccountStatusOffline InstallationAccountStatus = "offline"
)

// AllInstallationAccountStatuses returns every installation account status.
func AllInstallationAccountStatuses() []InstallationAccountStatus {
	return []InstallationAccountStatus{
		InstallationAccountStatusReady, InstallationAccountStatusBusy,
		InstallationAccountStatusOffline,
	}
}

// Valid reports whether s is one of the closed list.
func (s InstallationAccountStatus) Valid() bool { return inList(s, AllInstallationAccountStatuses()) }

// DeliveryItemKind is the kind of one connector delivery item.
type DeliveryItemKind string

// Delivery item kinds.
const (
	DeliveryItemKindBreadcrumb DeliveryItemKind = "breadcrumb"
	DeliveryItemKindMessage    DeliveryItemKind = "message"
)

// AllDeliveryItemKinds returns every delivery item kind.
func AllDeliveryItemKinds() []DeliveryItemKind {
	return []DeliveryItemKind{DeliveryItemKindBreadcrumb, DeliveryItemKindMessage}
}

// Valid reports whether k is one of the closed list.
func (k DeliveryItemKind) Valid() bool { return inList(k, AllDeliveryItemKinds()) }

// EffectiveWakeMode is how a session is effectively woken: push or poll, or
// on_message when it sleeps in a handoff. It extends WakeMode, it does not
// replace the stored WakeMode (push/poll only).
type EffectiveWakeMode string

// Effective wake modes.
const (
	EffectiveWakeModePush      EffectiveWakeMode = "push"
	EffectiveWakeModePoll      EffectiveWakeMode = "poll"
	EffectiveWakeModeOnMessage EffectiveWakeMode = "on_message"
)

// AllEffectiveWakeModes returns every effective wake mode.
func AllEffectiveWakeModes() []EffectiveWakeMode {
	return []EffectiveWakeMode{
		EffectiveWakeModePush, EffectiveWakeModePoll, EffectiveWakeModeOnMessage,
	}
}

// Valid reports whether m is one of the closed list.
func (m EffectiveWakeMode) Valid() bool { return inList(m, AllEffectiveWakeModes()) }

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

// AllToolConnectionStates returns every tool connection state.
func AllToolConnectionStates() []ToolConnectionState {
	return []ToolConnectionState{
		ToolConnectionStateConnected,
		ToolConnectionStateDisconnected,
		ToolConnectionStateUnknown,
		ToolConnectionStateDegraded,
	}
}

// Valid reports whether s is one of the closed list.
func (s ToolConnectionState) Valid() bool { return inList(s, AllToolConnectionStates()) }

// EnrollmentKind is the kind of an enrollment request (machine/application).
type EnrollmentKind string

// Enrollment kinds.
const (
	EnrollmentKindMachine EnrollmentKind = "machine"
	EnrollmentKindApplication EnrollmentKind = "application"
)

// AllEnrollmentKinds returns every enrollment kind.
func AllEnrollmentKinds() []EnrollmentKind {
	return []EnrollmentKind{EnrollmentKindMachine, EnrollmentKindApplication}
}

// Valid reports whether k is one of the closed list.
func (k EnrollmentKind) Valid() bool { return inList(k, AllEnrollmentKinds()) }

// AgentFeedbackStatus is the triage status of an agent feedback item.
type AgentFeedbackStatus string

// Agent feedback statuses.
const (
	AgentFeedbackStatusOpen     AgentFeedbackStatus = "open"
	AgentFeedbackStatusTriaged  AgentFeedbackStatus = "triaged"
	AgentFeedbackStatusResolved AgentFeedbackStatus = "resolved"
	AgentFeedbackStatusWontfix  AgentFeedbackStatus = "wontfix"
)

// AllAgentFeedbackStatuses returns every agent feedback status.
func AllAgentFeedbackStatuses() []AgentFeedbackStatus {
	return []AgentFeedbackStatus{
		AgentFeedbackStatusOpen,
		AgentFeedbackStatusTriaged,
		AgentFeedbackStatusResolved,
		AgentFeedbackStatusWontfix,
	}
}

// Valid reports whether s is one of the closed list.
func (s AgentFeedbackStatus) Valid() bool { return inList(s, AllAgentFeedbackStatuses()) }

// ArbitrationKind is the trigger kind of an automatic model arbitration entry.
type ArbitrationKind string

// Arbitration kinds.
const (
	ArbitrationKindSpawn    ArbitrationKind = "spawn"
	ArbitrationKindHandoff  ArbitrationKind = "handoff"
	ArbitrationKindRelaunch ArbitrationKind = "relaunch"
)

// AllArbitrationKinds returns every arbitration kind.
func AllArbitrationKinds() []ArbitrationKind {
	return []ArbitrationKind{
		ArbitrationKindSpawn,
		ArbitrationKindHandoff,
		ArbitrationKindRelaunch,
	}
}

// Valid reports whether k is one of the closed list.
func (k ArbitrationKind) Valid() bool { return inList(k, AllArbitrationKinds()) }

// NetworkLinkKind is the edge kind in the UI network graph.
type NetworkLinkKind string

// Network link kinds.
const (
	NetworkLinkKindRuns         NetworkLinkKind = "runs"
	NetworkLinkKindParticipates NetworkLinkKind = "participates"
)

// AllNetworkLinkKinds returns every network link kind.
func AllNetworkLinkKinds() []NetworkLinkKind {
	return []NetworkLinkKind{
		NetworkLinkKindRuns,
		NetworkLinkKindParticipates,
	}
}

// Valid reports whether k is one of the closed list.
func (k NetworkLinkKind) Valid() bool { return inList(k, AllNetworkLinkKinds()) }
