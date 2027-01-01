package domain

import "odea/shared/apiv3"

// It is not the activity of the agent (working, waiting, idle) nor the presence of a person (available, busy, away).
type SessionState = apiv3.SessionState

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

func AllSessionStates() []SessionState { return apiv3.AllSessionStates() }

type PulseScope = apiv3.PulseScope

const (
	PulseScopeDefault = apiv3.PulseScopeDefault
	PulseScopeProject = apiv3.PulseScopeProject
	PulseScopeAll     = apiv3.PulseScopeAll
)

func AllPulseScopes() []PulseScope { return apiv3.AllPulseScopes() }

// Not ActorKind, which classifies the credential of an incoming request.
type AuditActorKind string

const (
	AuditActorUser    = "user"
	AuditActorAgent   = "agent"
	AuditActorService = "service"
	AuditActorSystem  = "system"
)

func AllAuditActorKinds() []AuditActorKind {
	return []AuditActorKind{AuditActorUser, AuditActorAgent, AuditActorService, AuditActorSystem}
}

func (k AuditActorKind) Valid() bool { return inList(k, AllAuditActorKinds()) }

type EnrollRepoState = apiv3.EnrollRepoState

const (
	EnrollRepoStateExists  = apiv3.EnrollRepoStateExists
	EnrollRepoStateFree    = apiv3.EnrollRepoStateFree
	EnrollRepoStateLinked  = apiv3.EnrollRepoStateLinked
	EnrollRepoStateRetired = apiv3.EnrollRepoStateRetired
)

func AllEnrollRepoStates() []EnrollRepoState { return apiv3.AllEnrollRepoStates() }

type ToolAccountState = apiv3.ToolAccountState

const (
	ToolAccountStateDetected  = apiv3.ToolAccountStateDetected
	ToolAccountStateConfirmed = apiv3.ToolAccountStateConfirmed
	ToolAccountStateExcluded  = apiv3.ToolAccountStateExcluded
	ToolAccountStateAbsent    = apiv3.ToolAccountStateAbsent
)

func AllToolAccountStates() []ToolAccountState { return apiv3.AllToolAccountStates() }

type ToolAccountMode string

const (
	ToolAccountModeActive     ToolAccountMode = "active"
	ToolAccountModeSuspended  ToolAccountMode = "suspended"
	ToolAccountModeManualOnly ToolAccountMode = "manual_only"
)

func AllToolAccountModes() []ToolAccountMode {
	return []ToolAccountMode{
		ToolAccountModeActive,
		ToolAccountModeSuspended,
		ToolAccountModeManualOnly,
	}
}

func (m ToolAccountMode) Valid() bool { return inList(m, AllToolAccountModes()) }

type CapabilityAnswerState = apiv3.CapabilityAnswerState

const (
	CapabilityAnswerYes = apiv3.CapabilityAnswerYes
	CapabilityAnswerNo  = apiv3.CapabilityAnswerNo
)

func AllCapabilityAnswerStates() []CapabilityAnswerState { return apiv3.AllCapabilityAnswerStates() }

type ConnectorHealthState string

const (
	ConnectorHealthConnected    ConnectorHealthState = "connected"
	ConnectorHealthDisconnected ConnectorHealthState = "disconnected"
	ConnectorHealthUnknown      ConnectorHealthState = "unknown"
	ConnectorHealthDegraded     ConnectorHealthState = "degraded"
)

func AllConnectorHealthStates() []ConnectorHealthState {
	return []ConnectorHealthState{
		ConnectorHealthConnected,
		ConnectorHealthDisconnected,
		ConnectorHealthUnknown,
		ConnectorHealthDegraded,
	}
}

func (s ConnectorHealthState) Valid() bool { return inList(s, AllConnectorHealthStates()) }

type EnrollmentState string

const (
	EnrollmentStatePending   EnrollmentState = "pending"
	EnrollmentStateApproved  EnrollmentState = "approved"
	EnrollmentStateRejected  EnrollmentState = "rejected"
	EnrollmentStateDelivered EnrollmentState = "delivered"
	EnrollmentStateExpired   EnrollmentState = "expired"
)

func AllEnrollmentStates() []EnrollmentState {
	return []EnrollmentState{
		EnrollmentStatePending,
		EnrollmentStateApproved,
		EnrollmentStateRejected,
		EnrollmentStateDelivered,
		EnrollmentStateExpired,
	}
}

func (s EnrollmentState) Valid() bool { return inList(s, AllEnrollmentStates()) }

type StarterState string

const (
	StarterStateReady       StarterState = "ready"
	StarterStateUnavailable StarterState = "unavailable"
)

func AllStarterStates() []StarterState {
	return []StarterState{StarterStateReady, StarterStateUnavailable}
}

func (s StarterState) Valid() bool { return inList(s, AllStarterStates()) }

type PresenceState = apiv3.PresenceState

const (
	PresenceStateAvailable = apiv3.PresenceStateAvailable
	PresenceStateBusy      = apiv3.PresenceStateBusy
	PresenceStateAway      = apiv3.PresenceStateAway
)

type RelaunchState = apiv3.RelaunchState

const (
	RelaunchStateNone      = apiv3.RelaunchStateNone
	RelaunchStateParallel  = apiv3.RelaunchStateParallel
	RelaunchStateQuestion  = apiv3.RelaunchStateQuestion
	RelaunchStateRestarted = apiv3.RelaunchStateRestarted
)

type UsageWindowName = apiv3.UsageWindowName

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

func AllUsageWindowNames() []UsageWindowName {
	return apiv3.AllUsageWindowNames()
}

type WelcomeAccess = apiv3.WelcomeAccess

const (
	WelcomeAccessAPI     = apiv3.WelcomeAccessAPI
	WelcomeAccessCommand = apiv3.WelcomeAccessCommand
)

type WakeupSource = apiv3.WakeupSource

const (
	WakeupSourceConnector   = apiv3.WakeupSourceConnector
	WakeupSourceDeclaration = apiv3.WakeupSourceDeclaration
	WakeupSourceEnded       = apiv3.WakeupSourceEnded
)

type QuotaUnit = apiv3.QuotaUnit

const (
	QuotaUnitAmount  = apiv3.QuotaUnitAmount
	QuotaUnitPercent = apiv3.QuotaUnitPercent
)

type CapabilitiesSource = apiv3.CapabilitiesSource

const (
	CapabilitiesSourceConnector = apiv3.CapabilitiesSourceConnector
)

type CapabilityLevel = apiv3.CapabilityLevel

const (
	CapabilityLevelSession      = apiv3.CapabilityLevelSession
	CapabilityLevelInstallation = apiv3.CapabilityLevelInstallation
	CapabilityLevelTool         = apiv3.CapabilityLevelTool
	CapabilityLevelToolAccount  = apiv3.CapabilityLevelToolAccount
	CapabilityLevelProvider     = apiv3.CapabilityLevelProvider
	CapabilityLevelMachine      = apiv3.CapabilityLevelMachine
)

func AllCapabilityLevels() []CapabilityLevel { return apiv3.AllCapabilityLevels() }

type ToolAccountType = apiv3.ToolAccountType

const (
	ToolAccountTypeAPI          = apiv3.ToolAccountTypeAPI
	ToolAccountTypeSubscription = apiv3.ToolAccountTypeSubscription
	ToolAccountTypeLocal        = apiv3.ToolAccountTypeLocal
)

type ProjectMCPMode = apiv3.ProjectMCPMode

type GlobalMCPScope = apiv3.GlobalMCPScope

const (
	ProjectMCPNative      = apiv3.ProjectMCPNative
	ProjectMCPInjected    = apiv3.ProjectMCPInjected
	ProjectMCPTranslated  = apiv3.ProjectMCPTranslated
	ProjectMCPUnsupported = apiv3.ProjectMCPUnsupported
	GlobalMCPIsolated     = apiv3.GlobalMCPIsolated
	GlobalMCPAuditable    = apiv3.GlobalMCPAuditable
	GlobalMCPUnauditable  = apiv3.GlobalMCPUnauditable
)

type WelcomeBirthKind = apiv3.WelcomeBirthKind

const (
	WelcomeBirthLaunched  = apiv3.WelcomeBirthLaunched
	WelcomeBirthManual    = apiv3.WelcomeBirthManual
	WelcomeBirthResumed   = apiv3.WelcomeBirthResumed
	WelcomeBirthSuccessor = apiv3.WelcomeBirthSuccessor
)

type CapabilityStaleKind = apiv3.CapabilityStaleKind

const (
	CapabilityStaleSkill = apiv3.CapabilityStaleSkill
	CapabilityStaleGuide = apiv3.CapabilityStaleGuide
)

type SessionStartOutcome = apiv3.SessionStartOutcome

const (
	SessionOutcomeAttached = apiv3.SessionOutcomeAttached
	SessionOutcomeCreated  = apiv3.SessionOutcomeCreated
	SessionOutcomeResumed  = apiv3.SessionOutcomeResumed
)

type AvailabilityDirection string

const (
	AvailabilityDirectionListen AvailabilityDirection = "listen"
	AvailabilityDirectionOpen   AvailabilityDirection = "open"
	AvailabilityDirectionBoth   AvailabilityDirection = "both"
)

func AllAvailabilityDirections() []AvailabilityDirection {
	return []AvailabilityDirection{AvailabilityDirectionListen, AvailabilityDirectionOpen, AvailabilityDirectionBoth}
}

func (d AvailabilityDirection) Valid() bool { return inList(d, AllAvailabilityDirections()) }

type AvailabilityActivityRole string

const (
	AvailabilityActivityRoleAnnouncer AvailabilityActivityRole = "announcer"
	AvailabilityActivityRoleTaker     AvailabilityActivityRole = "taker"
)

func AllAvailabilityActivityRoles() []AvailabilityActivityRole {
	return []AvailabilityActivityRole{AvailabilityActivityRoleAnnouncer, AvailabilityActivityRoleTaker}
}

func (r AvailabilityActivityRole) Valid() bool { return inList(r, AllAvailabilityActivityRoles()) }

type SessionAnswerReason string

const (
	SessionAnswerReasonSubscriptionSuspended SessionAnswerReason = AnswerReasonSubscriptionSuspended
	SessionAnswerReasonSubscriptionPaused    SessionAnswerReason = AnswerReasonSubscriptionPaused
)

func AllSessionAnswerReasons() []SessionAnswerReason {
	return []SessionAnswerReason{SessionAnswerReasonSubscriptionSuspended, SessionAnswerReasonSubscriptionPaused}
}

func (r SessionAnswerReason) Valid() bool { return inList(r, AllSessionAnswerReasons()) }

type CapabilityScope string

const (
	CapabilityScopeAccount      CapabilityScope = "account"
	CapabilityScopeInstallation CapabilityScope = "installation"
	CapabilityScopeMachine      CapabilityScope = "machine"
	CapabilityScopeSession      CapabilityScope = "session"
)

func AllCapabilityScopes() []CapabilityScope {
	return []CapabilityScope{
		CapabilityScopeAccount,
		CapabilityScopeInstallation,
		CapabilityScopeMachine,
		CapabilityScopeSession,
	}
}

func (s CapabilityScope) Valid() bool { return inList(s, AllCapabilityScopes()) }

type CapabilityEntryKind = apiv3.CapabilityEntryKind

const (
	CapabilityEntryKindYes           = apiv3.CapabilityEntryKindYes
	CapabilityEntryKindUnsupported   = apiv3.CapabilityEntryKindUnsupported
	CapabilityEntryKindUnavailable   = apiv3.CapabilityEntryKindUnavailable
	CapabilityEntryKindNotApplicable = apiv3.CapabilityEntryKindNotApplicable
)

// A tool may report another slug; it is kept as-is when read.
type EffortLevel string

const (
	EffortLevelLow    EffortLevel = "low"
	EffortLevelMedium EffortLevel = "medium"
	EffortLevelHigh   EffortLevel = "high"
	EffortLevelXHigh  EffortLevel = "xhigh"
	EffortLevelMax    EffortLevel = "max"
)

func AllEffortLevels() []EffortLevel {
	return []EffortLevel{
		EffortLevelLow, EffortLevelMedium, EffortLevelHigh,
		EffortLevelXHigh, EffortLevelMax,
	}
}

func (e EffortLevel) Valid() bool { return inList(e, AllEffortLevels()) }
