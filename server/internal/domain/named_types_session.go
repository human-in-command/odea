package domain

// SessionState is the structural state of a session as the pulse, the session
// sheet and the delivery receipts show it. It is not the activity of the agent
// (working, waiting, idle) nor the presence of a person (available, busy, away).
type SessionState string

// Session states.
const (
	SessionStateListening   = "listening"
	SessionStateBusy        = "busy"
	SessionStateUnreachable = "unreachable"
	SessionStateInactive    = "inactive"
	SessionStateEnded       = "ended"
	SessionStateHibernated  = "hibernated"
	SessionStateInterface   = "interface"
	SessionStateNoSession   = "no_session"
)

// AllSessionStates returns every session state.
func AllSessionStates() []SessionState {
	return []SessionState{
		SessionStateListening, SessionStateBusy, SessionStateWillNotAnswer,
		SessionStateUnreachable, SessionStateInactive, SessionStateEnded,
		SessionStateHibernated, SessionStateInterface, SessionStateNoSession,
	}
}

// Valid reports whether s is one of the closed list.
func (s SessionState) Valid() bool { return inList(s, AllSessionStates()) }

// AuditActorKind is who did what in the audit log (audit_log.actor_kind). It is
// not ActorKind, which classifies the credential of an incoming request.
type AuditActorKind string

// Audit actor kinds.
const (
	AuditActorUser    = "user"
	AuditActorAgent   = "agent"
	AuditActorService = "service"
	AuditActorSystem  = "system"
)

// AllAuditActorKinds returns every audit actor kind.
func AllAuditActorKinds() []AuditActorKind {
	return []AuditActorKind{AuditActorUser, AuditActorAgent, AuditActorService, AuditActorSystem}
}

// Valid reports whether k is one of the closed list.
func (k AuditActorKind) Valid() bool { return inList(k, AllAuditActorKinds()) }

// EnrollRepoState is the registration state of a repository on enrollment.
type EnrollRepoState string

// Enrollment repository states.
const (
	EnrollRepoStateExists EnrollRepoState = "exists"
	EnrollRepoStateFree   EnrollRepoState = "free"
	EnrollRepoStateLinked EnrollRepoState = "linked"
)

// AllEnrollRepoStates returns every enrollment repository state.
func AllEnrollRepoStates() []EnrollRepoState {
	return []EnrollRepoState{EnrollRepoStateExists, EnrollRepoStateFree, EnrollRepoStateLinked}
}

// Valid reports whether s is one of the closed list.
func (s EnrollRepoState) Valid() bool { return inList(s, AllEnrollRepoStates()) }

// ToolAccountState is the choice state of a tool account.
type ToolAccountState string

// Tool account states.
const (
	ToolAccountStateDetected  ToolAccountState = "detected"
	ToolAccountStateConfirmed ToolAccountState = "confirmed"
	ToolAccountStateExcluded  ToolAccountState = "excluded"
	ToolAccountStateAbsent    ToolAccountState = "absent"
)

// AllToolAccountStates returns every tool account state.
func AllToolAccountStates() []ToolAccountState {
	return []ToolAccountState{
		ToolAccountStateDetected,
		ToolAccountStateConfirmed,
		ToolAccountStateExcluded,
		ToolAccountStateAbsent,
	}
}

// Valid reports whether s is one of the closed list.
func (s ToolAccountState) Valid() bool { return inList(s, AllToolAccountStates()) }

// ToolAccountMode is the operational mode of a tool account.
type ToolAccountMode string

// Tool account modes.
const (
	ToolAccountModeActive     ToolAccountMode = "active"
	ToolAccountModeSuspended  ToolAccountMode = "suspended"
	ToolAccountModeManualOnly ToolAccountMode = "manual_only"
)

// AllToolAccountModes returns every tool account mode.
func AllToolAccountModes() []ToolAccountMode {
	return []ToolAccountMode{
		ToolAccountModeActive,
		ToolAccountModeSuspended,
		ToolAccountModeManualOnly,
	}
}

// Valid reports whether m is one of the closed list.
func (m ToolAccountMode) Valid() bool { return inList(m, AllToolAccountModes()) }

// CapabilityAnswerState is the yes/no state of a capability answer.
type CapabilityAnswerState string

// Capability answer states.
const (
	CapabilityAnswerYes CapabilityAnswerState = "yes"
	CapabilityAnswerNo  CapabilityAnswerState = "no"
)

// AllCapabilityAnswerStates returns every capability answer state.
func AllCapabilityAnswerStates() []CapabilityAnswerState {
	return []CapabilityAnswerState{CapabilityAnswerYes, CapabilityAnswerNo}
}

// Valid reports whether s is one of the closed list.
func (s CapabilityAnswerState) Valid() bool { return inList(s, AllCapabilityAnswerStates()) }

// ConnectorHealthState is the connection health state of a machine connector.
type ConnectorHealthState string

// Connector health states.
const (
	ConnectorHealthConnected    ConnectorHealthState = "connected"
	ConnectorHealthDisconnected ConnectorHealthState = "disconnected"
	ConnectorHealthUnknown      ConnectorHealthState = "unknown"
	ConnectorHealthDegraded     ConnectorHealthState = "degraded"
)

// AllConnectorHealthStates returns every connector health state.
func AllConnectorHealthStates() []ConnectorHealthState {
	return []ConnectorHealthState{
		ConnectorHealthConnected,
		ConnectorHealthDisconnected,
		ConnectorHealthUnknown,
		ConnectorHealthDegraded,
	}
}

// Valid reports whether s is one of the closed list.
func (s ConnectorHealthState) Valid() bool { return inList(s, AllConnectorHealthStates()) }

// EnrollmentState is the lifecycle state of a machine/application enrollment.
type EnrollmentState string

// Enrollment states.
const (
	EnrollmentStatePending   EnrollmentState = "pending"
	EnrollmentStateApproved  EnrollmentState = "approved"
	EnrollmentStateRejected  EnrollmentState = "rejected"
	EnrollmentStateDelivered EnrollmentState = "delivered"
	EnrollmentStateExpired   EnrollmentState = "expired"
)

// AllEnrollmentStates returns every enrollment state.
func AllEnrollmentStates() []EnrollmentState {
	return []EnrollmentState{
		EnrollmentStatePending,
		EnrollmentStateApproved,
		EnrollmentStateRejected,
		EnrollmentStateDelivered,
		EnrollmentStateExpired,
	}
}

// Valid reports whether s is one of the closed list.
func (s EnrollmentState) Valid() bool { return inList(s, AllEnrollmentStates()) }

// StarterState is the availability state of a session starter.
type StarterState string

// Starter states.
const (
	StarterStateReady       StarterState = "ready"
	StarterStateUnavailable StarterState = "unavailable"
)

// AllStarterStates returns every starter state.
func AllStarterStates() []StarterState {
	return []StarterState{StarterStateReady, StarterStateUnavailable}
}

// Valid reports whether s is one of the closed list.
func (s StarterState) Valid() bool { return inList(s, AllStarterStates()) }

// PresenceState is the self-declared presence of a running session.
type PresenceState string

// Presence states.
const (
	PresenceStateAvailable PresenceState = "available"
	PresenceStateBusy      PresenceState = "busy"
	PresenceStateAway      PresenceState = "away"
)

// AllPresenceStates returns every session presence state.
func AllPresenceStates() []PresenceState {
	return []PresenceState{PresenceStateAvailable, PresenceStateBusy, PresenceStateAway}
}

// Valid reports whether s is one of the closed list.
func (s PresenceState) Valid() bool { return inList(s, AllPresenceStates()) }

// RelaunchState is the relaunch status of a session in pulse.
type RelaunchState string

// Relaunch states.
const (
	RelaunchStateNone      RelaunchState = "none"
	RelaunchStateParallel  RelaunchState = "parallel"
	RelaunchStateQuestion  RelaunchState = "question"
	RelaunchStateRestarted RelaunchState = "restarted"
)

// AllRelaunchStates returns every session relaunch state.
func AllRelaunchStates() []RelaunchState {
	return []RelaunchState{
		RelaunchStateNone,
		RelaunchStateParallel,
		RelaunchStateQuestion,
		RelaunchStateRestarted,
	}
}

// Valid reports whether s is one of the closed list.
func (s RelaunchState) Valid() bool { return inList(s, AllRelaunchStates()) }

// UsageWindowName is a named time window for the UI usage endpoint.
type UsageWindowName string

// Usage window names.
const (
	UsageWindow15m UsageWindowName = "15m"
	UsageWindow1h  UsageWindowName = "1h"
	UsageWindow6h  UsageWindowName = "6h"
	UsageWindow24h UsageWindowName = "24h"
	UsageWindow7d  UsageWindowName = "7d"
)

// AllUsageWindowNames returns every usage window name.
func AllUsageWindowNames() []UsageWindowName {
	return []UsageWindowName{
		UsageWindow15m,
		UsageWindow1h,
		UsageWindow6h,
		UsageWindow24h,
		UsageWindow7d,
	}
}

// Valid reports whether w is one of the closed list.
func (w UsageWindowName) Valid() bool { return inList(w, AllUsageWindowNames()) }

// WelcomeAccess is how the caller can access the welcome sheet.
type WelcomeAccess string

// Welcome access modes.
const (
	WelcomeAccessAPI     WelcomeAccess = "api"
	WelcomeAccessCommand WelcomeAccess = "command"
)

// AllWelcomeAccesses returns every welcome access mode.
func AllWelcomeAccesses() []WelcomeAccess {
	return []WelcomeAccess{WelcomeAccessAPI, WelcomeAccessCommand}
}

// Valid reports whether a is one of the closed list.
func (a WelcomeAccess) Valid() bool { return inList(a, AllWelcomeAccesses()) }

// WakeupSource is where a session's wakeup status comes from.
type WakeupSource string

// Wakeup sources.
const (
	WakeupSourceConnector   WakeupSource = "connector"
	WakeupSourceDeclaration WakeupSource = "declaration"
	WakeupSourceEnded       WakeupSource = "ended"
)

// AllWakeupSources returns every wakeup source.
func AllWakeupSources() []WakeupSource {
	return []WakeupSource{
		WakeupSourceConnector,
		WakeupSourceDeclaration,
		WakeupSourceEnded,
	}
}

// Valid reports whether s is one of the closed list.
func (s WakeupSource) Valid() bool { return inList(s, AllWakeupSources()) }

// QuotaUnit is the measurement unit of a quota window.
type QuotaUnit string

// Quota units.
const (
	QuotaUnitAmount  QuotaUnit = "amount"
	QuotaUnitPercent QuotaUnit = "percent"
)

// AllQuotaUnits returns every quota unit.
func AllQuotaUnits() []QuotaUnit {
	return []QuotaUnit{QuotaUnitAmount, QuotaUnitPercent}
}

// Valid reports whether u is one of the closed list.
func (u QuotaUnit) Valid() bool { return inList(u, AllQuotaUnits()) }

// CapabilitiesSource is where a session's capability declaration originates.
type CapabilitiesSource string

// Capabilities sources.
const (
	CapabilitiesSourceConnector CapabilitiesSource = "connector"
)

// AllCapabilitiesSources returns every capabilities source.
func AllCapabilitiesSources() []CapabilitiesSource {
	return []CapabilitiesSource{CapabilitiesSourceConnector}
}

// Valid reports whether s is one of the closed list.
func (s CapabilitiesSource) Valid() bool { return inList(s, AllCapabilitiesSources()) }

// CapabilityLevel is the scope level at which a capability is declared.
type CapabilityLevel string

// Capability levels.
const (
	CapabilityLevelSession      CapabilityLevel = "session"
	CapabilityLevelInstallation CapabilityLevel = "installation"
	CapabilityLevelTool         CapabilityLevel = "tool"
	CapabilityLevelToolAccount  CapabilityLevel = "tool_account"
	CapabilityLevelProvider     CapabilityLevel = "provider"
	CapabilityLevelMachine      CapabilityLevel = "machine"
)

// AllCapabilityLevels returns every capability level.
func AllCapabilityLevels() []CapabilityLevel {
	return []CapabilityLevel{
		CapabilityLevelSession, CapabilityLevelInstallation, CapabilityLevelTool,
		CapabilityLevelToolAccount, CapabilityLevelProvider, CapabilityLevelMachine,
	}
}

// Valid reports whether l is one of the closed list.
func (l CapabilityLevel) Valid() bool { return inList(l, AllCapabilityLevels()) }

// ToolAccountType is the billing/auth kind of a tool account.
type ToolAccountType string

// Tool account types.
const (
	ToolAccountTypeAPI          ToolAccountType = "api"
	ToolAccountTypeSubscription ToolAccountType = "subscription"
)

// AllToolAccountTypes returns every tool account type.
func AllToolAccountTypes() []ToolAccountType {
	return []ToolAccountType{ToolAccountTypeAPI, ToolAccountTypeSubscription}
}

// Valid reports whether t is one of the closed list.
func (t ToolAccountType) Valid() bool { return inList(t, AllToolAccountTypes()) }

// WelcomeBirthKind describes how a session originated in the welcome sheet.
type WelcomeBirthKind string

// Welcome birth kinds.
const (
	WelcomeBirthLaunched  WelcomeBirthKind = "launched"
	WelcomeBirthManual    WelcomeBirthKind = "manual"
	WelcomeBirthResumed   WelcomeBirthKind = "resumed"
	WelcomeBirthSuccessor WelcomeBirthKind = "successor"
)

// AllWelcomeBirthKinds returns every welcome birth kind.
func AllWelcomeBirthKinds() []WelcomeBirthKind {
	return []WelcomeBirthKind{
		WelcomeBirthLaunched, WelcomeBirthManual, WelcomeBirthResumed, WelcomeBirthSuccessor,
	}
}

// Valid reports whether k is one of the closed list.
func (k WelcomeBirthKind) Valid() bool { return inList(k, AllWelcomeBirthKinds()) }

// CapabilityStaleKind is the kind of an outdated instruction file reported by the connector.
type CapabilityStaleKind string

// Stale item kinds.
const (
	CapabilityStaleSkill CapabilityStaleKind = "skill"
	CapabilityStaleGuide CapabilityStaleKind = "guide"
)

// AllCapabilityStaleKinds returns every stale item kind.
func AllCapabilityStaleKinds() []CapabilityStaleKind {
	return []CapabilityStaleKind{CapabilityStaleSkill, CapabilityStaleGuide}
}

// Valid reports whether k is one of the closed list.
func (k CapabilityStaleKind) Valid() bool { return inList(k, AllCapabilityStaleKinds()) }

// SessionStartOutcome is the outcome of a POST /api/v3/sessions declaration.
type SessionStartOutcome string

// Session start outcomes.
const (
	SessionOutcomeAttached SessionStartOutcome = "attached"
	SessionOutcomeCreated  SessionStartOutcome = "created"
	SessionOutcomeResumed  SessionStartOutcome = "resumed"
)

// AllSessionStartOutcomes returns every session start outcome.
func AllSessionStartOutcomes() []SessionStartOutcome {
	return []SessionStartOutcome{SessionOutcomeAttached, SessionOutcomeCreated, SessionOutcomeResumed}
}

// Valid reports whether o is one of the closed list.
func (o SessionStartOutcome) Valid() bool { return inList(o, AllSessionStartOutcomes()) }

// AvailabilityDirection is the direction of an agent's team availability.
type AvailabilityDirection string

// Availability directions.
const (
	AvailabilityDirectionListen AvailabilityDirection = "listen"
	AvailabilityDirectionOpen   AvailabilityDirection = "open"
	AvailabilityDirectionBoth   AvailabilityDirection = "both"
)

// AllAvailabilityDirections returns every availability direction.
func AllAvailabilityDirections() []AvailabilityDirection {
	return []AvailabilityDirection{AvailabilityDirectionListen, AvailabilityDirectionOpen, AvailabilityDirectionBoth}
}

// Valid reports whether d is one of the closed list.
func (d AvailabilityDirection) Valid() bool { return inList(d, AllAvailabilityDirections()) }

// AvailabilityActivityRole is the role of an agent in an availability activity item.
type AvailabilityActivityRole string

// Availability activity roles.
const (
	AvailabilityActivityRoleAnnouncer AvailabilityActivityRole = "announcer"
	AvailabilityActivityRoleTaker     AvailabilityActivityRole = "taker"
)

// AllAvailabilityActivityRoles returns every availability activity role.
func AllAvailabilityActivityRoles() []AvailabilityActivityRole {
	return []AvailabilityActivityRole{AvailabilityActivityRoleAnnouncer, AvailabilityActivityRoleTaker}
}

// Valid reports whether r is one of the closed list.
func (r AvailabilityActivityRole) Valid() bool { return inList(r, AllAvailabilityActivityRoles()) }

// SessionAnswerReason is why a session will not answer for now (#895).
type SessionAnswerReason string

// Session answer reasons.
const (
	SessionAnswerReasonSubscriptionSuspended SessionAnswerReason = AnswerReasonSubscriptionSuspended
	SessionAnswerReasonSubscriptionPaused    SessionAnswerReason = AnswerReasonSubscriptionPaused
)

// AllSessionAnswerReasons returns every session answer reason.
func AllSessionAnswerReasons() []SessionAnswerReason {
	return []SessionAnswerReason{SessionAnswerReasonSubscriptionSuspended, SessionAnswerReasonSubscriptionPaused}
}

// Valid reports whether r is one of the closed list.
func (r SessionAnswerReason) Valid() bool { return inList(r, AllSessionAnswerReasons()) }

// CapabilityScope is the scope of a capability definition in the catalog.
type CapabilityScope string

// Capability scopes.
const (
	CapabilityScopeInstallation CapabilityScope = "installation"
	CapabilityScopeMachine      CapabilityScope = "machine"
	CapabilityScopeSession      CapabilityScope = "session"
)

// AllCapabilityScopes returns every capability scope.
func AllCapabilityScopes() []CapabilityScope {
	return []CapabilityScope{CapabilityScopeInstallation, CapabilityScopeMachine, CapabilityScopeSession}
}

// Valid reports whether s is one of the closed list.
func (s CapabilityScope) Valid() bool { return inList(s, AllCapabilityScopes()) }

// ActivityState is the measured activity of a session, as a connector reports
// it and NormalizeActivityState canonicalizes it. An unknown value a connector
// already sent is kept as-is when read; Valid is for input only.
type ActivityState string

// Activity states.
const (
	ActivityStateWorking ActivityState = "working"
	ActivityStateWaiting ActivityState = "waiting"
	ActivityStateIdle    ActivityState = "idle"
	ActivityStateUnknown ActivityState = "unknown"
)

// AllActivityStates returns every activity state.
func AllActivityStates() []ActivityState {
	return []ActivityState{
		ActivityStateWorking, ActivityStateWaiting,
		ActivityStateIdle, ActivityStateUnknown,
	}
}

// Valid reports whether s is one of the closed list.
func (s ActivityState) Valid() bool { return inList(s, AllActivityStates()) }

// CapabilityEntryKind is the kind of a capability answer: "yes" when declared,
// otherwise the absence kind the server normalized (shared/apiv3).
type CapabilityEntryKind string

// Capability entry kinds.
const (
	CapabilityEntryKindYes           CapabilityEntryKind = "yes"
	CapabilityEntryKindUnsupported   CapabilityEntryKind = "unsupported"
	CapabilityEntryKindUnavailable   CapabilityEntryKind = "unavailable"
	CapabilityEntryKindNotApplicable CapabilityEntryKind = "not_applicable"
)

// AllCapabilityEntryKinds returns every capability entry kind.
func AllCapabilityEntryKinds() []CapabilityEntryKind {
	return []CapabilityEntryKind{
		CapabilityEntryKindYes, CapabilityEntryKindUnsupported,
		CapabilityEntryKindUnavailable, CapabilityEntryKindNotApplicable,
	}
}

// Valid reports whether k is one of the closed list.
func (k CapabilityEntryKind) Valid() bool { return inList(k, AllCapabilityEntryKinds()) }

// EffortLevel is a reasoning effort slug a session reports or an effort action
// asks for. A tool may report another slug; it is kept as-is when read.
type EffortLevel string

// Effort levels, lightest to heaviest (the domain effortOrder keys).
const (
	EffortLevelLow    EffortLevel = "low"
	EffortLevelMedium EffortLevel = "medium"
	EffortLevelHigh   EffortLevel = "high"
	EffortLevelXHigh  EffortLevel = "xhigh"
	EffortLevelMax    EffortLevel = "max"
)

// AllEffortLevels returns every effort level.
func AllEffortLevels() []EffortLevel {
	return []EffortLevel{
		EffortLevelLow, EffortLevelMedium, EffortLevelHigh,
		EffortLevelXHigh, EffortLevelMax,
	}
}

// Valid reports whether e is one of the closed list.
func (e EffortLevel) Valid() bool { return inList(e, AllEffortLevels()) }

// HumanPresenceState is the self-declared presence of a signed-in human in the
// interface. It is not PresenceState, which is a running session's presence.
type HumanPresenceState string

// Human presence states.
const (
	HumanPresenceStateOnline  HumanPresenceState = "online"
	HumanPresenceStateRecent  HumanPresenceState = "recent"
	HumanPresenceStateOffline HumanPresenceState = "offline"
)

// AllHumanPresenceStates returns every human presence state.
func AllHumanPresenceStates() []HumanPresenceState {
	return []HumanPresenceState{
		HumanPresenceStateOnline, HumanPresenceStateRecent, HumanPresenceStateOffline,
	}
}

// Valid reports whether s is one of the closed list.
func (s HumanPresenceState) Valid() bool { return inList(s, AllHumanPresenceStates()) }

// GatewayPresenceState is the seen-state of a code gateway (guest) presence.
type GatewayPresenceState string

// Gateway presence states.
const (
	GatewayPresenceStateNever  GatewayPresenceState = "never"
	GatewayPresenceStateActive GatewayPresenceState = "active"
	GatewayPresenceStateSeen   GatewayPresenceState = "seen"
	GatewayPresenceStateSilent GatewayPresenceState = "silent"
)

// AllGatewayPresenceStates returns every gateway presence state.
func AllGatewayPresenceStates() []GatewayPresenceState {
	return []GatewayPresenceState{
		GatewayPresenceStateNever, GatewayPresenceStateActive,
		GatewayPresenceStateSeen, GatewayPresenceStateSilent,
	}
}

// Valid reports whether s is one of the closed list.
func (s GatewayPresenceState) Valid() bool { return inList(s, AllGatewayPresenceStates()) }

// MachineKind is the kind of an enrolled machine or application
// (machines.kind, enrollments.kind).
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
