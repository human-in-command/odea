package domain

// Closed lists of the messaging objects. Each type owns its values here; the
// constants stay untyped so the layers that still carry a plain string compile
// while they are moved to the type one layer at a time. A value read from the
// database converts with X(s) and is never rejected: Valid is for input only.

// ThreadState is the lifecycle state of a thread (threads.state).
type ThreadState string

// AllThreadStates returns every thread state.
func AllThreadStates() []ThreadState {
	return []ThreadState{ThreadStateOpen, ThreadStateClosed, ThreadStateArchived}
}

// Valid reports whether s is one of the closed list.
func (s ThreadState) Valid() bool { return inList(s, AllThreadStates()) }

// ThreadAccess is the access policy of a thread (threads.access).
type ThreadAccess string

// AllThreadAccesses returns every thread access policy.
func AllThreadAccesses() []ThreadAccess {
	return []ThreadAccess{ThreadAccessFree, ThreadAccessInvitation}
}

// Valid reports whether a is one of the closed list.
func (a ThreadAccess) Valid() bool { return inList(a, AllThreadAccesses()) }

// WakeMode is how a session is woken for a message: the connector pushes it, or
// the session polls on its own schedule.
type WakeMode string

// Wake modes.
const (
	WakeModePush WakeMode = "push"
	WakeModePoll WakeMode = "poll"
)

// AllWakeModes returns every wake mode.
func AllWakeModes() []WakeMode { return []WakeMode{WakeModePush, WakeModePoll} }

// Valid reports whether m is one of the closed list.
func (m WakeMode) Valid() bool { return inList(m, AllWakeModes()) }

// RequesterKind is who asked for an action or a handoff.
type RequesterKind string

// Requester kinds.
const (
	RequesterKindAgent    RequesterKind = "agent"
	RequesterKindHuman    RequesterKind = "human"
	RequesterKindOperator RequesterKind = "operator"
)

// AllRequesterKinds returns every requester kind.
func AllRequesterKinds() []RequesterKind {
	return []RequesterKind{RequesterKindAgent, RequesterKindHuman, RequesterKindOperator}
}

// Valid reports whether k is one of the closed list.
func (k RequesterKind) Valid() bool { return inList(k, AllRequesterKinds()) }

// MessageKind is the kind of a thread message (messages.kind).
type MessageKind string

// AllMessageKinds returns every message kind.
func AllMessageKinds() []MessageKind {
	return []MessageKind{MessageKindMessage, MessageKindRequest, MessageKindSystem}
}

// Valid reports whether k is one of the closed list.
func (k MessageKind) Valid() bool { return inList(k, AllMessageKinds()) }

// TeamRequestState is the state of a team join request.
type TeamRequestState string

// Team join request states.
const (
	TeamRequestStateOpen      TeamRequestState = "open"
	TeamRequestStateAccepted  TeamRequestState = "accepted"
	TeamRequestStateRejected  TeamRequestState = "rejected"
	TeamRequestStateWithdrawn TeamRequestState = "withdrawn"
)

// AllTeamRequestStates returns every team join request state.
func AllTeamRequestStates() []TeamRequestState {
	return []TeamRequestState{
		TeamRequestStateOpen,
		TeamRequestStateAccepted,
		TeamRequestStateRejected,
		TeamRequestStateWithdrawn,
	}
}

// Valid reports whether s is one of the closed list.
func (s TeamRequestState) Valid() bool { return inList(s, AllTeamRequestStates()) }

// AnnouncementState is the state of a thread announcement.
type AnnouncementState string

// Announcement states.
const (
	AnnouncementStateActive    AnnouncementState = "active"
	AnnouncementStateDone      AnnouncementState = "done"
	AnnouncementStateStopped   AnnouncementState = "stopped"
	AnnouncementStateWithdrawn AnnouncementState = "withdrawn"
)

// AllAnnouncementStates returns every announcement state.
func AllAnnouncementStates() []AnnouncementState {
	return []AnnouncementState{
		AnnouncementStateActive,
		AnnouncementStateDone,
		AnnouncementStateStopped,
		AnnouncementStateWithdrawn,
	}
}

// Valid reports whether s is one of the closed list.
func (s AnnouncementState) Valid() bool { return inList(s, AllAnnouncementStates()) }

// WelcomeRequestState is the delivery state of a request on a welcome sheet.
type WelcomeRequestState string

// Welcome request states.
const (
	WelcomeRequestStatePending    WelcomeRequestState = "pending"
	WelcomeRequestStateReceived   WelcomeRequestState = "received"
	WelcomeRequestStateInProgress WelcomeRequestState = "in_progress"
	WelcomeRequestStateDone       WelcomeRequestState = "done"
)

// AllWelcomeRequestStates returns every welcome request state.
func AllWelcomeRequestStates() []WelcomeRequestState {
	return []WelcomeRequestState{
		WelcomeRequestStatePending,
		WelcomeRequestStateReceived,
		WelcomeRequestStateInProgress,
		WelcomeRequestStateDone,
	}
}

// Valid reports whether s is one of the closed list.
func (s WelcomeRequestState) Valid() bool { return inList(s, AllWelcomeRequestStates()) }

// BreadcrumbKind is the kind of a thread breadcrumb.
type BreadcrumbKind string

// AllBreadcrumbKinds returns every breadcrumb kind.
func AllBreadcrumbKinds() []BreadcrumbKind {
	return []BreadcrumbKind{
		BreadcrumbKindInvitation,
		BreadcrumbKindLifeSign,
		BreadcrumbKindReaction,
		BreadcrumbKindRestart,
		BreadcrumbKindSignal,
	}
}

// Valid reports whether k is one of the closed list.
func (k BreadcrumbKind) Valid() bool { return inList(k, AllBreadcrumbKinds()) }

// DecisionKind is the kind of an entry in a thread's decision log.
type DecisionKind string

// Decision kinds.
const (
	DecisionKindClose    DecisionKind = "close"
	DecisionKindDecision DecisionKind = "decision"
	DecisionKindMandate  DecisionKind = "mandate"
	DecisionKindRename   DecisionKind = "rename"
	DecisionKindReopen   DecisionKind = "reopen"
)

// AllDecisionKinds returns every decision kind.
func AllDecisionKinds() []DecisionKind {
	return []DecisionKind{
		DecisionKindClose,
		DecisionKindDecision,
		DecisionKindMandate,
		DecisionKindRename,
		DecisionKindReopen,
	}
}

// Valid reports whether k is one of the closed list.
func (k DecisionKind) Valid() bool { return inList(k, AllDecisionKinds()) }

// MessageDisplay is the display size hint of a thread message.
type MessageDisplay string

// Message display modes.
const (
	MessageDisplayInline MessageDisplay = "inline"
	MessageDisplayLarge  MessageDisplay = "large"
)

// AllMessageDisplays returns every message display mode.
func AllMessageDisplays() []MessageDisplay {
	return []MessageDisplay{MessageDisplayInline, MessageDisplayLarge}
}

// Valid reports whether d is one of the closed list.
func (d MessageDisplay) Valid() bool { return inList(d, AllMessageDisplays()) }

// ThreadClosedReason is why a thread was closed.
type ThreadClosedReason string

// Thread closed reasons beyond the untyped cold/no_agent constants in thread_no_agent_close.go.
const (
	ThreadClosedReasonOperator  ThreadClosedReason = "operator"
	ThreadClosedReasonVoluntary ThreadClosedReason = "voluntary"
)

// AllThreadClosedReasons returns every thread closed reason.
func AllThreadClosedReasons() []ThreadClosedReason {
	return []ThreadClosedReason{
		ThreadClosedReasonCold,
		ThreadClosedReasonNoAgent,
		ThreadClosedReasonOperator,
		ThreadClosedReasonVoluntary,
	}
}

// Valid reports whether r is one of the closed list.
func (r ThreadClosedReason) Valid() bool { return inList(r, AllThreadClosedReasons()) }

// ThreadTier is the recency tier of a thread in list views.
type ThreadTier string

// Thread tiers.
const (
	ThreadTierArchived ThreadTier = "archived"
	ThreadTierCold     ThreadTier = "cold"
	ThreadTierFresh    ThreadTier = "fresh"
	ThreadTierWarm     ThreadTier = "warm"
)

// AllThreadTiers returns every thread tier.
func AllThreadTiers() []ThreadTier {
	return []ThreadTier{
		ThreadTierArchived,
		ThreadTierCold,
		ThreadTierFresh,
		ThreadTierWarm,
	}
}

// Valid reports whether t is one of the closed list.
func (t ThreadTier) Valid() bool { return inList(t, AllThreadTiers()) }

// ThreadType is the structural type of a thread ("closed" when closed, "" when open).
type ThreadType string

// Thread types.
const (
	ThreadTypeClosed ThreadType = "closed"
)

// AllThreadTypes returns every non-empty thread type.
func AllThreadTypes() []ThreadType {
	return []ThreadType{ThreadTypeClosed}
}

// Valid reports whether t is one of the closed list.
func (t ThreadType) Valid() bool { return inList(t, AllThreadTypes()) }

// ThreadEntry is how a caller can enter a thread in the list view.
type ThreadEntry string

// Thread entry modes.
const (
	ThreadEntryAvailability ThreadEntry = "availability"
	ThreadEntryFree         ThreadEntry = "free"
	ThreadEntryParticipant  ThreadEntry = "participant"
	ThreadEntryRequest      ThreadEntry = "request"
)

// AllThreadEntries returns every thread entry mode.
func AllThreadEntries() []ThreadEntry {
	return []ThreadEntry{
		ThreadEntryAvailability,
		ThreadEntryFree,
		ThreadEntryParticipant,
		ThreadEntryRequest,
	}
}

// Valid reports whether e is one of the closed list.
func (e ThreadEntry) Valid() bool { return inList(e, AllThreadEntries()) }

// ThreadMandateMode is the mode of a thread's mandate.
type ThreadMandateMode string

// Thread mandate modes.
const (
	ThreadMandateModeFixed    ThreadMandateMode = "fixed"
	ThreadMandateModeFloating ThreadMandateMode = "floating"
)

// AllThreadMandateModes returns every thread mandate mode.
func AllThreadMandateModes() []ThreadMandateMode {
	return []ThreadMandateMode{ThreadMandateModeFixed, ThreadMandateModeFloating}
}

// Valid reports whether m is one of the closed list.
func (m ThreadMandateMode) Valid() bool { return inList(m, AllThreadMandateModes()) }

// inList reports whether v is one of the listed values.
func inList[T comparable](v T, all []T) bool {
	for _, a := range all {
		if a == v {
			return true
		}
	}
	return false
}
