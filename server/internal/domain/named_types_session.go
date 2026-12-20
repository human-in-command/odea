package domain

import "odea/shared/apiv3"

// SessionState aliases apiv3.SessionState so domain, httpapi, and shared/apiv3
// share the closed list defined once. It is not the activity of the agent
// (working, waiting, idle) nor the presence of a person (available, busy, away).
type SessionState = apiv3.SessionState

// Session states.
const (
	SessionStateListening     = apiv3.SessionStateListening
	SessionStateBusy          = apiv3.SessionStateBusy
	SessionStateWillNotAnswer = apiv3.SessionStateWillNotAnswer
	SessionStateUnreachable   = apiv3.SessionStateUnreachable
	SessionStateInactive      = apiv3.SessionStateInactive
	SessionStateEnded         = apiv3.SessionStateEnded
	SessionStateHibernated    = apiv3.SessionStateHibernated
	SessionStateInterface     = apiv3.SessionStateInterface
	SessionStateNoSession     = apiv3.SessionStateNoSession
)

// AllSessionStates returns every session state.
func AllSessionStates() []SessionState { return apiv3.AllSessionStates() }

// PulseScope aliases apiv3.PulseScope so domain and httpapi share the closed list.
type PulseScope = apiv3.PulseScope

// Pulse scopes.
const (
	PulseScopeDefault = apiv3.PulseScopeDefault
	PulseScopeProject = apiv3.PulseScopeProject
	PulseScopeAll     = apiv3.PulseScopeAll
)

// AllPulseScopes returns every pulse scope mode.
func AllPulseScopes() []PulseScope { return apiv3.AllPulseScopes() }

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

// EnrollRepoState aliases apiv3.EnrollRepoState so domain and httpapi share the
// closed list defined once in shared/apiv3.
type EnrollRepoState = apiv3.EnrollRepoState

// Enrollment repository states.
const (
	EnrollRepoStateExists  = apiv3.EnrollRepoStateExists
	EnrollRepoStateFree    = apiv3.EnrollRepoStateFree
	EnrollRepoStateLinked  = apiv3.EnrollRepoStateLinked
	EnrollRepoStateRetired = apiv3.EnrollRepoStateRetired
)

// AllEnrollRepoStates returns every enrollment repository state.
func AllEnrollRepoStates() []EnrollRepoState { return apiv3.AllEnrollRepoStates() }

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

// PresenceState aliases apiv3.PresenceState so domain and httpapi share the
// closed list defined once in shared/apiv3.
type PresenceState = apiv3.PresenceState

// Presence states.
const (
	PresenceStateAvailable = apiv3.PresenceStateAvailable
	PresenceStateBusy      = apiv3.PresenceStateBusy
	PresenceStateAway      = apiv3.PresenceStateAway
)

// RelaunchState aliases apiv3.RelaunchState so domain and httpapi share the
// closed list defined once in shared/apiv3.
type RelaunchState = apiv3.RelaunchState

// Relaunch states.
const (
	RelaunchStateNone      = apiv3.RelaunchStateNone
	RelaunchStateParallel  = apiv3.RelaunchStateParallel
	RelaunchStateQuestion  = apiv3.RelaunchStateQuestion
	RelaunchStateRestarted = apiv3.RelaunchStateRestarted
)

// UsageWindowName aliases apiv3.UsageWindowName so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type UsageWindowName = apiv3.UsageWindowName

// Usage window names.
const (
	UsageWindow15m    = apiv3.UsageWindow15m
	UsageWindow1h     = apiv3.UsageWindow1h
	UsageWindow5h     = apiv3.UsageWindow5h
	UsageWindow24h    = apiv3.UsageWindow24h
	UsageWindow7d     = apiv3.UsageWindow7d
	UsageWindow30d    = apiv3.UsageWindow30d
	UsageWindow90d    = apiv3.UsageWindow90d
	UsageWindowAll    = apiv3.UsageWindowAll
	UsageWindowCustom = apiv3.UsageWindowCustom
)

// AllUsageWindowNames returns every usage window name.
func AllUsageWindowNames() []UsageWindowName {
	return apiv3.AllUsageWindowNames()
}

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
	ToolAccountTypeLocal        ToolAccountType = "local"
)

// AllToolAccountTypes returns every tool account type.
func AllToolAccountTypes() []ToolAccountType {
	return []ToolAccountType{ToolAccountTypeAPI, ToolAccountTypeSubscription, ToolAccountTypeLocal}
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
	CapabilityScopeAccount      CapabilityScope = "account"
	CapabilityScopeInstallation CapabilityScope = "installation"
	CapabilityScopeMachine      CapabilityScope = "machine"
	CapabilityScopeSession      CapabilityScope = "session"
)

// AllCapabilityScopes returns every capability scope.
func AllCapabilityScopes() []CapabilityScope {
	return []CapabilityScope{
		CapabilityScopeAccount,
		CapabilityScopeInstallation,
		CapabilityScopeMachine,
		CapabilityScopeSession,
	}
}

// Valid reports whether s is one of the closed list.
func (s CapabilityScope) Valid() bool { return inList(s, AllCapabilityScopes()) }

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
