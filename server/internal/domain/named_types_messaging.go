package domain

import "odea/shared/apiv3"

// Closed lists of the messaging objects. Each type owns its values here; the
// constants stay untyped so the layers that still carry a plain string compile
// while they are moved to the type one layer at a time. A value read from the
// database converts with X(s) and is never rejected: Valid is for input only.

// ThreadState aliases apiv3.ThreadState so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ThreadState = apiv3.ThreadState

// AllThreadStates returns every thread state.
func AllThreadStates() []ThreadState { return apiv3.AllThreadStates() }

// ThreadAccess aliases apiv3.ThreadAccess so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ThreadAccess = apiv3.ThreadAccess

// AllThreadAccesses returns every thread access policy.
func AllThreadAccesses() []ThreadAccess { return apiv3.AllThreadAccesses() }

// WakeMode aliases apiv3.WakeMode so domain and httpapi share the closed list
// defined once in shared/apiv3.
type WakeMode = apiv3.WakeMode

// Wake modes.
const (
	WakeModePush = apiv3.WakeModePush
	WakeModePoll = apiv3.WakeModePoll
)

// RequesterKind aliases apiv3.RequesterKind so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type RequesterKind = apiv3.RequesterKind

// Requester kinds.
const (
	RequesterKindAgent    = apiv3.RequesterKindAgent
	RequesterKindHuman    = apiv3.RequesterKindHuman
	RequesterKindOperator = apiv3.RequesterKindOperator
)

// MessageKind aliases apiv3.MessageKind so domain, app, and httpapi share
// the closed list defined once in shared/apiv3.
type MessageKind = apiv3.MessageKind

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

// AnnouncementState aliases apiv3.AnnouncementState so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type AnnouncementState = apiv3.AnnouncementState

// Announcement states.
const (
	AnnouncementStateActive    = apiv3.AnnouncementStateActive
	AnnouncementStateDone      = apiv3.AnnouncementStateDone
	AnnouncementStateStopped   = apiv3.AnnouncementStateStopped
	AnnouncementStateWithdrawn = apiv3.AnnouncementStateWithdrawn
)

// AllAnnouncementStates returns every announcement state.
func AllAnnouncementStates() []AnnouncementState { return apiv3.AllAnnouncementStates() }

// WelcomeRequestState aliases apiv3.WelcomeRequestState so domain, httpapi,
// and connector share the closed list defined once in shared/apiv3.
type WelcomeRequestState = apiv3.WelcomeRequestState

// Welcome request states.
const (
	WelcomeRequestStatePending    = apiv3.WelcomeRequestStatePending
	WelcomeRequestStateReceived   = apiv3.WelcomeRequestStateReceived
	WelcomeRequestStateInProgress = apiv3.WelcomeRequestStateInProgress
	WelcomeRequestStateDone       = apiv3.WelcomeRequestStateDone
)

// BreadcrumbKind aliases apiv3.BreadcrumbKind so domain, app, and httpapi
// share the closed list defined once in shared/apiv3.
type BreadcrumbKind = apiv3.BreadcrumbKind

// DecisionKind aliases apiv3.DecisionKind so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type DecisionKind = apiv3.DecisionKind

// Decision kinds.
const (
	DecisionKindClose    = apiv3.DecisionKindClose
	DecisionKindDecision = apiv3.DecisionKindDecision
	DecisionKindMandate  = apiv3.DecisionKindMandate
	DecisionKindRename   = apiv3.DecisionKindRename
	DecisionKindReopen   = apiv3.DecisionKindReopen
)

// MessageDisplay is the display size hint of a thread message.
type MessageDisplay = apiv3.MessageDisplay

// Message display modes.
const (
	MessageDisplayInline = apiv3.MessageDisplayInline
	MessageDisplayLarge  = apiv3.MessageDisplayLarge
)

// ThreadClosedReason aliases apiv3.ThreadClosedReason so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type ThreadClosedReason = apiv3.ThreadClosedReason

// Thread closed reasons beyond the cold/no_agent constants in thread_no_agent_close.go.
const (
	ThreadClosedReasonOperator  = apiv3.ThreadClosedReasonOperator
	ThreadClosedReasonVoluntary = apiv3.ThreadClosedReasonVoluntary
)

// AllThreadClosedReasons returns every thread closed reason.
func AllThreadClosedReasons() []ThreadClosedReason { return apiv3.AllThreadClosedReasons() }

// ThreadTier aliases apiv3.ThreadTier so domain, httpapi, and connector share
// the closed list defined once in shared/apiv3.
type ThreadTier = apiv3.ThreadTier

// Thread tiers.
const (
	ThreadTierArchived = apiv3.ThreadTierArchived
	ThreadTierCold     = apiv3.ThreadTierCold
	ThreadTierFresh    = apiv3.ThreadTierFresh
	ThreadTierWarm     = apiv3.ThreadTierWarm
)

// ThreadType aliases apiv3.ThreadType so domain, httpapi, and connector share
// the closed list defined once in shared/apiv3.
type ThreadType = apiv3.ThreadType

// Thread types.
const (
	ThreadTypeClosed = apiv3.ThreadTypeClosed
)

// ThreadEntry aliases apiv3.ThreadEntry so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ThreadEntry = apiv3.ThreadEntry

// Thread entry modes.
const (
	ThreadEntryAvailability = apiv3.ThreadEntryAvailability
	ThreadEntryFree         = apiv3.ThreadEntryFree
	ThreadEntryParticipant  = apiv3.ThreadEntryParticipant
	ThreadEntryRequest      = apiv3.ThreadEntryRequest
)

// ThreadMandateMode aliases apiv3.ThreadMandateMode so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type ThreadMandateMode = apiv3.ThreadMandateMode

// Thread mandate modes.
const (
	ThreadMandateModeFixed    = apiv3.ThreadMandateModeFixed
	ThreadMandateModeFloating = apiv3.ThreadMandateModeFloating
)

// ParticipantRole aliases apiv3.ParticipantRole so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type ParticipantRole = apiv3.ParticipantRole

// WakeupState aliases apiv3.WakeupState so domain, httpapi, and connector share
// the closed list defined once in shared/apiv3.
type WakeupState = apiv3.WakeupState

// MessageEvent is the kind of a system event carried by a thread message.
type MessageEvent string

// Message system events.
const (
	MessageEventAnswerAutomatic        MessageEvent = "answer_automatic"
	MessageEventAnswerCorrected        MessageEvent = "answer_corrected"
	MessageEventBlockRemark            MessageEvent = "block_remark"
	MessageEventBlockStatus            MessageEvent = "block_status"
	MessageEventClosed                 MessageEvent = "closed"
	MessageEventClosedCold             MessageEvent = "closed_cold"
	MessageEventClosedNoAgent          MessageEvent = "closed_no_agent"
	MessageEventDocument               MessageEvent = "document"
	MessageEventDocumentRemark         MessageEvent = "document_remark"
	MessageEventEffort                 MessageEvent = "effort"
	MessageEventEndDone                MessageEvent = "end_done"
	MessageEventEndFailed              MessageEvent = "end_failed"
	MessageEventEndRequested           MessageEvent = "end_requested"
	MessageEventEndWarned              MessageEvent = "end_warned"
	MessageEventGatewayProposal        MessageEvent = "gateway_proposal"
	MessageEventGatewayProposalDecided MessageEvent = "gateway_proposal_decided"
	MessageEventGoal                   MessageEvent = "goal"
	MessageEventInviteApproved         MessageEvent = "invite_approved"
	MessageEventInvitePending          MessageEvent = "invite_pending"
	MessageEventInviteRefused          MessageEvent = "invite_refused"
	MessageEventInvited                MessageEvent = "invited"
	MessageEventJoined                 MessageEvent = "joined"
	MessageEventLaunch                 MessageEvent = "launch"
	MessageEventLaunchDone             MessageEvent = "launch_done"
	MessageEventLaunchFailed           MessageEvent = "launch_failed"
	MessageEventLeft                   MessageEvent = "left"
	MessageEventMandate                MessageEvent = "mandate"
	MessageEventOpened                 MessageEvent = "opened"
	MessageEventQuestionClosed         MessageEvent = "question_closed"
	MessageEventQuestionReminder       MessageEvent = "question_reminder"
	MessageEventRemoved                MessageEvent = "removed"
	MessageEventRenamed                MessageEvent = "renamed"
	MessageEventReopened               MessageEvent = "reopened"
	MessageEventRequestWithdrawn       MessageEvent = "request_withdrawn"
	MessageEventSecretForHuman         MessageEvent = "secret_for_human"
	MessageEventStepAdded              MessageEvent = "step_added"
	MessageEventStepRemoved            MessageEvent = "step_removed"
	MessageEventStepStatus             MessageEvent = "step_status"
	MessageEventWaitingTurn            MessageEvent = "waiting_turn"
	MessageEventWake                   MessageEvent = "wake"
)

var legacyMessageEvents = []MessageEvent{
	MessageEventEffort,
	MessageEventStepAdded,
	MessageEventStepRemoved,
	MessageEventStepStatus,
}

// AllMessageEvents returns every system message event: AllEventKinds plus
// historical event names still carried by older messages.
func AllMessageEvents() []MessageEvent {
	kinds := AllEventKinds()
	out := make([]MessageEvent, 0, len(kinds)+len(legacyMessageEvents))
	for _, k := range kinds {
		out = append(out, MessageEvent(k))
	}
	out = append(out, legacyMessageEvents...)
	return out
}

// Valid reports whether e is one of the closed list.
func (e MessageEvent) Valid() bool { return inList(e, AllMessageEvents()) }

// PresetPlace is where a preset appears in the UI.
type PresetPlace string

// Preset places.
const (
	PresetPlaceThread PresetPlace = "thread"
	PresetPlaceForYou PresetPlace = "for_you"
	PresetPlaceBoth   PresetPlace = "both"
)

// AllPresetPlaces returns every preset placement.
func AllPresetPlaces() []PresetPlace {
	return []PresetPlace{PresetPlaceThread, PresetPlaceForYou, PresetPlaceBoth}
}

// Valid reports whether p is one of the closed list.
func (p PresetPlace) Valid() bool { return inList(p, AllPresetPlaces()) }

// ThreadMarkKind aliases apiv3.ThreadMarkKind so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type ThreadMarkKind = apiv3.ThreadMarkKind

// Thread mark kinds.
const (
	ThreadMarkKindPin        = apiv3.ThreadMarkKindPin
	ThreadMarkKindWaiting    = apiv3.ThreadMarkKindWaiting
	ThreadMarkKindBackground = apiv3.ThreadMarkKindBackground
)

// AuthFactorKind is the kind of an authentication factor change alert.
type AuthFactorKind string

// Auth factor kinds.
const (
	AuthFactorKindPasskey AuthFactorKind = "passkey"
	AuthFactorKindCode    AuthFactorKind = "code"
)

// AllAuthFactorKinds returns every auth factor kind.
func AllAuthFactorKinds() []AuthFactorKind {
	return []AuthFactorKind{AuthFactorKindPasskey, AuthFactorKindCode}
}

// Valid reports whether k is one of the closed list.
func (k AuthFactorKind) Valid() bool { return inList(k, AllAuthFactorKinds()) }

// AuthFactorAction is what happened to an authentication factor.
type AuthFactorAction string

// Auth factor actions.
const (
	AuthFactorActionAdded   AuthFactorAction = "added"
	AuthFactorActionRemoved AuthFactorAction = "removed"
	AuthFactorActionChanged AuthFactorAction = "changed"
)

// AllAuthFactorActions returns every auth factor action.
func AllAuthFactorActions() []AuthFactorAction {
	return []AuthFactorAction{AuthFactorActionAdded, AuthFactorActionRemoved, AuthFactorActionChanged}
}

// Valid reports whether a is one of the closed list.
func (a AuthFactorAction) Valid() bool { return inList(a, AllAuthFactorActions()) }

// InviteStatus aliases apiv3.InviteStatus so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type InviteStatus = apiv3.InviteStatus

// Invite statuses.
const (
	InviteStatusPendingOwnerApproval = apiv3.InviteStatusPendingOwnerApproval
	InviteStatusWaitingForSession    = apiv3.InviteStatusWaitingForSession
)

// AnnouncementWireState aliases apiv3.AnnouncementWireState so domain, httpapi,
// and connector share the closed list defined once in shared/apiv3.
type AnnouncementWireState = apiv3.AnnouncementWireState

// Announcement take states.
const (
	AnnouncementWireStateOpen  = apiv3.AnnouncementWireStateOpen
	AnnouncementWireStateTaken = apiv3.AnnouncementWireStateTaken
)

// GatewayPresenceState is the presence state of a code gateway.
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

// AvailabilityActivityState is the state of an availability activity item.
type AvailabilityActivityState string

// Availability activity states.
const (
	AvailabilityActivityStateOpen     AvailabilityActivityState = "open"
	AvailabilityActivityStateTaken    AvailabilityActivityState = "taken"
	AvailabilityActivityStateReleased AvailabilityActivityState = "released"
	AvailabilityActivityStateRevoked  AvailabilityActivityState = "revoked"
)

// AllAvailabilityActivityStates returns every availability activity state.
func AllAvailabilityActivityStates() []AvailabilityActivityState {
	return []AvailabilityActivityState{
		AvailabilityActivityStateOpen, AvailabilityActivityStateTaken,
		AvailabilityActivityStateReleased, AvailabilityActivityStateRevoked,
	}
}

// Valid reports whether s is one of the closed list.
func (s AvailabilityActivityState) Valid() bool { return inList(s, AllAvailabilityActivityStates()) }

// OrgAccountState is the state of an organization account (users.state).
type OrgAccountState string

// Org account states.
const (
	OrgAccountStateActive    OrgAccountState = "active"
	OrgAccountStateSuspended OrgAccountState = "suspended"
)

// AllOrgAccountStates returns every org account state.
func AllOrgAccountStates() []OrgAccountState {
	return []OrgAccountState{OrgAccountStateActive, OrgAccountStateSuspended}
}

// Valid reports whether s is one of the closed list.
func (s OrgAccountState) Valid() bool { return inList(s, AllOrgAccountStates()) }

// WelcomeRepoQuestionKind aliases apiv3.WelcomeRepoQuestionKind so domain,
// httpapi, and connector share the closed list defined once in shared/apiv3.
type WelcomeRepoQuestionKind = apiv3.WelcomeRepoQuestionKind

// Welcome repository question kinds.
const (
	WelcomeRepoQuestionKindMissingSheet = apiv3.WelcomeRepoQuestionKindMissingSheet
	WelcomeRepoQuestionKindMachineDrift = apiv3.WelcomeRepoQuestionKindMachineDrift
	WelcomeRepoQuestionKindToReview     = apiv3.WelcomeRepoQuestionKindToReview
	WelcomeRepoQuestionKindDisputed     = apiv3.WelcomeRepoQuestionKindDisputed
	WelcomeRepoQuestionKindStale        = apiv3.WelcomeRepoQuestionKindStale
)

// inList reports whether v is one of the listed values.
func inList[T comparable](v T, all []T) bool {
	for _, a := range all {
		if a == v {
			return true
		}
	}
	return false
}
