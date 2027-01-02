package apiv3

// ToolAccountState is the choice state of a tool account or machine inventory item.
type ToolAccountState string

const (
	ToolAccountStateDetected  ToolAccountState = "detected"
	ToolAccountStateConfirmed ToolAccountState = "confirmed"
	ToolAccountStateExcluded  ToolAccountState = "excluded"
	ToolAccountStateAbsent    ToolAccountState = "absent"
	ToolAccountStateRemoved   ToolAccountState = "removed"
)

func AllToolAccountStates() []ToolAccountState {
	return []ToolAccountState{
		ToolAccountStateDetected,
		ToolAccountStateConfirmed,
		ToolAccountStateExcluded,
		ToolAccountStateAbsent,
		ToolAccountStateRemoved,
	}
}

func (s ToolAccountState) Valid() bool {
	switch s {
	case ToolAccountStateDetected, ToolAccountStateConfirmed, ToolAccountStateExcluded, ToolAccountStateAbsent, ToolAccountStateRemoved:
		return true
	default:
		return false
	}
}

// ToolAccountType is the billing/auth kind of a tool account.
type ToolAccountType string

const (
	ToolAccountTypeAPI          ToolAccountType = "api"
	ToolAccountTypeSubscription ToolAccountType = "subscription"
	ToolAccountTypeLocal        ToolAccountType = "local"
)

func AllToolAccountTypes() []ToolAccountType {
	return []ToolAccountType{ToolAccountTypeAPI, ToolAccountTypeSubscription, ToolAccountTypeLocal}
}

func (t ToolAccountType) Valid() bool {
	switch t {
	case ToolAccountTypeAPI, ToolAccountTypeSubscription, ToolAccountTypeLocal:
		return true
	default:
		return false
	}
}

// CapabilityAnswerState is the yes/no state of a capability answer.
type CapabilityAnswerState string

const (
	CapabilityAnswerYes CapabilityAnswerState = "yes"
	CapabilityAnswerNo  CapabilityAnswerState = "no"
)

func AllCapabilityAnswerStates() []CapabilityAnswerState {
	return []CapabilityAnswerState{CapabilityAnswerYes, CapabilityAnswerNo}
}

func (s CapabilityAnswerState) Valid() bool {
	return s == CapabilityAnswerYes || s == CapabilityAnswerNo
}

// CapabilityEntryKind is the kind of a capability answer: "yes" when declared,
// otherwise the absence kind normalized by the server.
type CapabilityEntryKind string

const (
	CapabilityEntryKindYes           CapabilityEntryKind = "yes"
	CapabilityEntryKindUnsupported   CapabilityEntryKind = "unsupported"
	CapabilityEntryKindUnavailable   CapabilityEntryKind = "unavailable"
	CapabilityEntryKindNotApplicable CapabilityEntryKind = "not_applicable"
)

func AllCapabilityEntryKinds() []CapabilityEntryKind {
	return []CapabilityEntryKind{
		CapabilityEntryKindYes,
		CapabilityEntryKindUnsupported,
		CapabilityEntryKindUnavailable,
		CapabilityEntryKindNotApplicable,
	}
}

func (k CapabilityEntryKind) Valid() bool {
	switch k {
	case CapabilityEntryKindYes, CapabilityEntryKindUnsupported,
		CapabilityEntryKindUnavailable, CapabilityEntryKindNotApplicable:
		return true
	default:
		return false
	}
}

// CapabilityLevel is the scope level at which a capability is declared.
type CapabilityLevel string

const (
	CapabilityLevelSession      CapabilityLevel = "session"
	CapabilityLevelInstallation CapabilityLevel = "installation"
	CapabilityLevelTool         CapabilityLevel = "tool"
	CapabilityLevelToolAccount  CapabilityLevel = "tool_account"
	CapabilityLevelProvider     CapabilityLevel = "provider"
	CapabilityLevelMachine      CapabilityLevel = "machine"
)

func AllCapabilityLevels() []CapabilityLevel {
	return []CapabilityLevel{
		CapabilityLevelSession,
		CapabilityLevelInstallation,
		CapabilityLevelTool,
		CapabilityLevelToolAccount,
		CapabilityLevelProvider,
		CapabilityLevelMachine,
	}
}

func (l CapabilityLevel) Valid() bool {
	switch l {
	case CapabilityLevelSession, CapabilityLevelInstallation, CapabilityLevelTool,
		CapabilityLevelToolAccount, CapabilityLevelProvider, CapabilityLevelMachine:
		return true
	default:
		return false
	}
}

// CapabilitiesSource is where a session's capability declaration originates.
type CapabilitiesSource string

const (
	CapabilitiesSourceConnector CapabilitiesSource = "connector"
)

func AllCapabilitiesSources() []CapabilitiesSource {
	return []CapabilitiesSource{CapabilitiesSourceConnector}
}

func (s CapabilitiesSource) Valid() bool {
	return s == CapabilitiesSourceConnector
}

// WakeupSource is where a session's wakeup status comes from.
type WakeupSource string

const (
	WakeupSourceConnector   WakeupSource = "connector"
	WakeupSourceDeclaration WakeupSource = "declaration"
	WakeupSourceEnded       WakeupSource = "ended"
)

func AllWakeupSources() []WakeupSource {
	return []WakeupSource{
		WakeupSourceConnector,
		WakeupSourceDeclaration,
		WakeupSourceEnded,
	}
}

func (s WakeupSource) Valid() bool {
	switch s {
	case WakeupSourceConnector, WakeupSourceDeclaration, WakeupSourceEnded:
		return true
	default:
		return false
	}
}

// QuotaUnit is the measurement unit of a quota window.
type QuotaUnit string

const (
	QuotaUnitAmount  QuotaUnit = "amount"
	QuotaUnitPercent QuotaUnit = "percent"
)

func AllQuotaUnits() []QuotaUnit {
	return []QuotaUnit{QuotaUnitAmount, QuotaUnitPercent}
}

func (u QuotaUnit) Valid() bool {
	return u == QuotaUnitAmount || u == QuotaUnitPercent
}

// EffectiveWakeMode is how a session is effectively woken: push or poll, or
// on_message when it sleeps in a handoff.
type EffectiveWakeMode string

const (
	EffectiveWakeModePush      EffectiveWakeMode = "push"
	EffectiveWakeModePoll      EffectiveWakeMode = "poll"
	EffectiveWakeModeOnMessage EffectiveWakeMode = "on_message"
)

func AllEffectiveWakeModes() []EffectiveWakeMode {
	return []EffectiveWakeMode{
		EffectiveWakeModePush,
		EffectiveWakeModePoll,
		EffectiveWakeModeOnMessage,
	}
}

func (m EffectiveWakeMode) Valid() bool {
	switch m {
	case EffectiveWakeModePush, EffectiveWakeModePoll, EffectiveWakeModeOnMessage:
		return true
	default:
		return false
	}
}

// PulseState is the live activity state reported by a connector pulse.
type PulseState string

const (
	PulseStateAliveIdle PulseState = "alive_idle"
	PulseStateAliveBusy PulseState = "alive_busy"
)

func AllPulseStates() []PulseState {
	return []PulseState{PulseStateAliveIdle, PulseStateAliveBusy}
}

func (s PulseState) Valid() bool {
	return s == PulseStateAliveIdle || s == PulseStateAliveBusy
}

// HandoffState is the state of a session handoff (handoffs.state).
type HandoffState string

const (
	HandoffStateNote       HandoffState = "handoff_note"
	HandoffStateLaunch     HandoffState = "launch"
	HandoffStateHibernated HandoffState = "hibernated"
	HandoffStateDone       HandoffState = "done"
	HandoffStateAbandoned  HandoffState = "abandoned"
)

func AllHandoffStates() []HandoffState {
	return []HandoffState{
		HandoffStateNote,
		HandoffStateLaunch,
		HandoffStateHibernated,
		HandoffStateDone,
		HandoffStateAbandoned,
	}
}

func (s HandoffState) Valid() bool {
	switch s {
	case HandoffStateNote, HandoffStateLaunch, HandoffStateHibernated,
		HandoffStateDone, HandoffStateAbandoned:
		return true
	default:
		return false
	}
}

// HandoffTrigger is what started a handoff (handoffs.trigger_kind).
type HandoffTrigger string

const (
	HandoffTriggerManual    HandoffTrigger = "manual"
	HandoffTriggerAuto      HandoffTrigger = "auto"
	HandoffTriggerHibernate HandoffTrigger = "hibernate"
)

func AllHandoffTriggers() []HandoffTrigger {
	return []HandoffTrigger{HandoffTriggerManual, HandoffTriggerAuto, HandoffTriggerHibernate}
}

func (t HandoffTrigger) Valid() bool {
	switch t {
	case HandoffTriggerManual, HandoffTriggerAuto, HandoffTriggerHibernate:
		return true
	default:
		return false
	}
}

// HandoffReturnState is the successor return state of a completed handoff.
type HandoffReturnState string

const (
	HandoffReturnReturned HandoffReturnState = "returned"
	HandoffReturnExpected HandoffReturnState = "expected"
	HandoffReturnSilent   HandoffReturnState = "silent"
)

func AllHandoffReturnStates() []HandoffReturnState {
	return []HandoffReturnState{
		HandoffReturnReturned,
		HandoffReturnExpected,
		HandoffReturnSilent,
	}
}

func (s HandoffReturnState) Valid() bool {
	switch s {
	case HandoffReturnReturned, HandoffReturnExpected, HandoffReturnSilent:
		return true
	default:
		return false
	}
}

// TerminateMode identifies how a session termination is carried out.
type TerminateMode string

const (
	TerminateModeProcess   TerminateMode = "process"
	TerminateModeAgoraOnly TerminateMode = "agora_seul"
	TerminateModeNone      TerminateMode = "none"
)

func AllTerminateModes() []TerminateMode {
	return []TerminateMode{TerminateModeProcess, TerminateModeAgoraOnly, TerminateModeNone}
}

func (m TerminateMode) Valid() bool {
	switch m {
	case TerminateModeProcess, TerminateModeAgoraOnly, TerminateModeNone:
		return true
	default:
		return false
	}
}

// AgentFeedbackStatus is the triage status of an agent feedback item.
type AgentFeedbackStatus string

const (
	AgentFeedbackStatusOpen     AgentFeedbackStatus = "open"
	AgentFeedbackStatusTriaged  AgentFeedbackStatus = "triaged"
	AgentFeedbackStatusResolved AgentFeedbackStatus = "resolved"
	AgentFeedbackStatusWontfix  AgentFeedbackStatus = "wontfix"
)

func AllAgentFeedbackStatuses() []AgentFeedbackStatus {
	return []AgentFeedbackStatus{
		AgentFeedbackStatusOpen,
		AgentFeedbackStatusTriaged,
		AgentFeedbackStatusResolved,
		AgentFeedbackStatusWontfix,
	}
}

func (s AgentFeedbackStatus) Valid() bool {
	switch s {
	case AgentFeedbackStatusOpen, AgentFeedbackStatusTriaged,
		AgentFeedbackStatusResolved, AgentFeedbackStatusWontfix:
		return true
	default:
		return false
	}
}

// UnreadPart names a part of an answer that the server could not read: the part
// is then empty in the answer, which says nothing about what it holds.
type UnreadPart string

const (
	UnreadPartMachineChoices      UnreadPart = "machine_choices"
	UnreadPartIgnoredRepositories UnreadPart = "ignored_repositories"
	UnreadPartAccountChoices      UnreadPart = "account_choices"
	UnreadPartQuotas              UnreadPart = "quotas"
	UnreadPartAccountAliases      UnreadPart = "account_aliases"
	UnreadPartToolAccounts        UnreadPart = "tool_accounts"
	UnreadPartConfirmedRoots      UnreadPart = "confirmed_roots"
	UnreadPartTokenActivity       UnreadPart = "token_activity"
	UnreadPartInstallations       UnreadPart = "installations"
	UnreadPartOpenSessions        UnreadPart = "open_sessions"
	UnreadPartMachineTokens       UnreadPart = "machine_tokens"
	UnreadPartMergeTargets        UnreadPart = "merge_targets"
	UnreadPartAgentIdentities     UnreadPart = "agent_identities"
	UnreadPartMachineLoad         UnreadPart = "machine_load"
	UnreadPartProjectCommands     UnreadPart = "project_commands"
)

const (
	UnreadPartThreadProjects    UnreadPart = "thread_projects"
	UnreadPartAwaitingHuman     UnreadPart = "awaiting_human"
	UnreadPartHumanWakeup       UnreadPart = "human_wakeup"
	UnreadPartThreadSheet       UnreadPart = "thread_sheet"
	UnreadPartSuccessorPresence UnreadPart = "successor_presence"
	UnreadPartAutoHandoffCount  UnreadPart = "auto_handoff_count"
	UnreadPartProjectIndex      UnreadPart = "project_index"
	UnreadPartStructureRequests UnreadPart = "structure_requests"
	UnreadPartStructureCrews    UnreadPart = "structure_crews"
)

const (
	UnreadPartRepoColors       UnreadPart = "repo_colors"
	UnreadPartMessageCounts    UnreadPart = "message_counts"
	UnreadPartSessionLaunches  UnreadPart = "session_launches"
	UnreadPartSessionProjects  UnreadPart = "session_projects"
	UnreadPartThreadSubjects   UnreadPart = "thread_subjects"
	UnreadPartMeasuredSince    UnreadPart = "measured_since"
	UnreadPartHandoffs         UnreadPart = "handoffs"
	UnreadPartQuotaHistory     UnreadPart = "quota_history"
	UnreadPartSubscriptions    UnreadPart = "subscriptions"
	UnreadPartCycleVolumes     UnreadPart = "cycle_volumes"
	UnreadPartAccountUsage     UnreadPart = "account_usage"
	UnreadPartSessionLineage   UnreadPart = "session_lineage"
	UnreadPartSessionThreads   UnreadPart = "session_threads"
	UnreadPartLastMessages     UnreadPart = "last_messages"
	UnreadPartSessionActions   UnreadPart = "session_actions"
	UnreadPartTakeovers        UnreadPart = "takeovers"
	UnreadPartThreadLinks      UnreadPart = "thread_links"
	UnreadPartEndedSessions    UnreadPart = "ended_sessions"
	UnreadPartLaunchThreads    UnreadPart = "launch_threads"
	UnreadPartSessionActivity  UnreadPart = "session_activity"
	UnreadPartScheduledWakeups UnreadPart = "scheduled_wakeups"
	UnreadPartOpenSeats        UnreadPart = "open_seats"
)
