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
