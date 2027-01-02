package domain

import "odea/shared/apiv3"

// Constants stay untyped while the layers that still carry a plain string move to the type one layer at a time.
// A value read from the database converts with X(s) and is never rejected:
// Valid is for input only.

type ThreadState = apiv3.ThreadState

func AllThreadStates() []ThreadState { return apiv3.AllThreadStates() }

type ThreadAccess = apiv3.ThreadAccess

func AllThreadAccesses() []ThreadAccess { return apiv3.AllThreadAccesses() }

type WakeMode = apiv3.WakeMode

const (
	WakeModePush = apiv3.WakeModePush
	WakeModePoll = apiv3.WakeModePoll
)

type RequesterKind = apiv3.RequesterKind

const (
	RequesterKindAgent    = apiv3.RequesterKindAgent
	RequesterKindHuman    = apiv3.RequesterKindHuman
	RequesterKindOperator = apiv3.RequesterKindOperator
)

type MessageKind = apiv3.MessageKind

type TeamRequestState string

const (
	TeamRequestStateOpen      TeamRequestState = "open"
	TeamRequestStateAccepted  TeamRequestState = "accepted"
	TeamRequestStateRejected  TeamRequestState = "rejected"
	TeamRequestStateWithdrawn TeamRequestState = "withdrawn"
)

func AllTeamRequestStates() []TeamRequestState {
	return []TeamRequestState{
		TeamRequestStateOpen,
		TeamRequestStateAccepted,
		TeamRequestStateRejected,
		TeamRequestStateWithdrawn,
	}
}

func (s TeamRequestState) Valid() bool { return inList(s, AllTeamRequestStates()) }

type AnnouncementState = apiv3.AnnouncementState

const (
	AnnouncementStateActive    = apiv3.AnnouncementStateActive
	AnnouncementStateDone      = apiv3.AnnouncementStateDone
	AnnouncementStateStopped   = apiv3.AnnouncementStateStopped
	AnnouncementStateWithdrawn = apiv3.AnnouncementStateWithdrawn
)

func AllAnnouncementStates() []AnnouncementState { return apiv3.AllAnnouncementStates() }

type WelcomeRequestState = apiv3.WelcomeRequestState

const (
	WelcomeRequestStatePending             = apiv3.WelcomeRequestStatePending
	WelcomeRequestStateReceived            = apiv3.WelcomeRequestStateReceived
	WelcomeRequestStateInProgress          = apiv3.WelcomeRequestStateInProgress
	WelcomeRequestStateDone                = apiv3.WelcomeRequestStateDone
	WelcomeRequestStateClosedWithoutAnswer = apiv3.WelcomeRequestStateClosedWithoutAnswer
)

type BreadcrumbKind = apiv3.BreadcrumbKind

type DecisionKind = apiv3.DecisionKind

const (
	DecisionKindClose    = apiv3.DecisionKindClose
	DecisionKindDecision = apiv3.DecisionKindDecision
	DecisionKindMandate  = apiv3.DecisionKindMandate
	DecisionKindRename   = apiv3.DecisionKindRename
	DecisionKindReopen   = apiv3.DecisionKindReopen
)

type MessageDisplay = apiv3.MessageDisplay

const (
	MessageDisplayInline = apiv3.MessageDisplayInline
	MessageDisplayLarge  = apiv3.MessageDisplayLarge
)

type ThreadClosedReason = apiv3.ThreadClosedReason

const (
	ThreadClosedReasonOperator  = apiv3.ThreadClosedReasonOperator
	ThreadClosedReasonVoluntary = apiv3.ThreadClosedReasonVoluntary
)

func AllThreadClosedReasons() []ThreadClosedReason { return apiv3.AllThreadClosedReasons() }

type ThreadTier = apiv3.ThreadTier

const (
	ThreadTierArchived = apiv3.ThreadTierArchived
	ThreadTierCold     = apiv3.ThreadTierCold
	ThreadTierFresh    = apiv3.ThreadTierFresh
	ThreadTierWarm     = apiv3.ThreadTierWarm
)

type ThreadType = apiv3.ThreadType

const (
	ThreadTypeClosed = apiv3.ThreadTypeClosed
)

type ThreadEntry = apiv3.ThreadEntry

const (
	ThreadEntryAvailability = apiv3.ThreadEntryAvailability
	ThreadEntryFree         = apiv3.ThreadEntryFree
	ThreadEntryParticipant  = apiv3.ThreadEntryParticipant
	ThreadEntryRequest      = apiv3.ThreadEntryRequest
)

type ThreadMandateMode = apiv3.ThreadMandateMode

const (
	ThreadMandateModeFixed    = apiv3.ThreadMandateModeFixed
	ThreadMandateModeFloating = apiv3.ThreadMandateModeFloating
)

type ParticipantRole = apiv3.ParticipantRole

type WakeupState = apiv3.WakeupState

type MessageEvent string

const (
	MessageEventAccessChanged          MessageEvent = "access_changed"
	MessageEventAnswerAutomatic        MessageEvent = "answer_automatic"
	MessageEventAnswerCorrected        MessageEvent = "answer_corrected"
	MessageEventAnswerMissing          MessageEvent = "answer_missing"
	MessageEventBlockRemark            MessageEvent = "block_remark"
	MessageEventBlockStatus            MessageEvent = "block_status"
	MessageEventClosed                 MessageEvent = "closed"
	MessageEventClosedCold             MessageEvent = "closed_cold"
	MessageEventClosedNoAgent          MessageEvent = "closed_no_agent"
	MessageEventCrewPaused             MessageEvent = "crew_paused"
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
	MessageEventQuestionExpired        MessageEvent = "question_expired"
	MessageEventRemoved                MessageEvent = "removed"
	MessageEventRenamed                MessageEvent = "renamed"
	MessageEventReopened               MessageEvent = "reopened"
	MessageEventRequestUnanswered      MessageEvent = "request_unanswered"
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
}

// Historical event names stay in the list because older messages still carry them.
func AllMessageEvents() []MessageEvent {
	kinds := AllEventKinds()
	out := make([]MessageEvent, 0, len(kinds)+len(legacyMessageEvents))
	for _, k := range kinds {
		out = append(out, MessageEvent(k))
	}
	out = append(out, legacyMessageEvents...)
	return out
}

func (e MessageEvent) Valid() bool { return inList(e, AllMessageEvents()) }

type PresetPlace string

const (
	PresetPlaceThread PresetPlace = "thread"
	PresetPlaceForYou PresetPlace = "for_you"
	PresetPlaceBoth   PresetPlace = "both"
)

func AllPresetPlaces() []PresetPlace {
	return []PresetPlace{PresetPlaceThread, PresetPlaceForYou, PresetPlaceBoth}
}

func (p PresetPlace) Valid() bool { return inList(p, AllPresetPlaces()) }

type ThreadMarkKind = apiv3.ThreadMarkKind

const (
	ThreadMarkKindPin        = apiv3.ThreadMarkKindPin
	ThreadMarkKindWaiting    = apiv3.ThreadMarkKindWaiting
	ThreadMarkKindBackground = apiv3.ThreadMarkKindBackground
)

type AuthFactorKind string

const (
	AuthFactorKindPasskey AuthFactorKind = "passkey"
	AuthFactorKindCode    AuthFactorKind = "code"
)

func AllAuthFactorKinds() []AuthFactorKind {
	return []AuthFactorKind{AuthFactorKindPasskey, AuthFactorKindCode}
}

func (k AuthFactorKind) Valid() bool { return inList(k, AllAuthFactorKinds()) }

type AuthFactorAction string

const (
	AuthFactorActionAdded   AuthFactorAction = "added"
	AuthFactorActionRemoved AuthFactorAction = "removed"
	AuthFactorActionChanged AuthFactorAction = "changed"
)

func AllAuthFactorActions() []AuthFactorAction {
	return []AuthFactorAction{AuthFactorActionAdded, AuthFactorActionRemoved, AuthFactorActionChanged}
}

func (a AuthFactorAction) Valid() bool { return inList(a, AllAuthFactorActions()) }

type InviteStatus = apiv3.InviteStatus

const (
	InviteStatusPendingOwnerApproval = apiv3.InviteStatusPendingOwnerApproval
	InviteStatusWaitingForSession    = apiv3.InviteStatusWaitingForSession
)

type AnnouncementWireState = apiv3.AnnouncementWireState

const (
	AnnouncementWireStateOpen  = apiv3.AnnouncementWireStateOpen
	AnnouncementWireStateTaken = apiv3.AnnouncementWireStateTaken
)

type GatewayPresenceState string

const (
	GatewayPresenceStateNever  GatewayPresenceState = "never"
	GatewayPresenceStateActive GatewayPresenceState = "active"
	GatewayPresenceStateSeen   GatewayPresenceState = "seen"
	GatewayPresenceStateSilent GatewayPresenceState = "silent"
)

func AllGatewayPresenceStates() []GatewayPresenceState {
	return []GatewayPresenceState{
		GatewayPresenceStateNever, GatewayPresenceStateActive,
		GatewayPresenceStateSeen, GatewayPresenceStateSilent,
	}
}

func (s GatewayPresenceState) Valid() bool { return inList(s, AllGatewayPresenceStates()) }

type AvailabilityActivityState string

const (
	AvailabilityActivityStateOpen     AvailabilityActivityState = "open"
	AvailabilityActivityStateTaken    AvailabilityActivityState = "taken"
	AvailabilityActivityStateReleased AvailabilityActivityState = "released"
	AvailabilityActivityStateRevoked  AvailabilityActivityState = "revoked"
)

func AllAvailabilityActivityStates() []AvailabilityActivityState {
	return []AvailabilityActivityState{
		AvailabilityActivityStateOpen, AvailabilityActivityStateTaken,
		AvailabilityActivityStateReleased, AvailabilityActivityStateRevoked,
	}
}

func (s AvailabilityActivityState) Valid() bool { return inList(s, AllAvailabilityActivityStates()) }

type OrgAccountState string

const (
	OrgAccountStateActive    OrgAccountState = "active"
	OrgAccountStateSuspended OrgAccountState = "suspended"
)

func AllOrgAccountStates() []OrgAccountState {
	return []OrgAccountState{OrgAccountStateActive, OrgAccountStateSuspended}
}

func (s OrgAccountState) Valid() bool { return inList(s, AllOrgAccountStates()) }

type WelcomeRepoQuestionKind = apiv3.WelcomeRepoQuestionKind

const (
	WelcomeRepoQuestionKindMissingSheet = apiv3.WelcomeRepoQuestionKindMissingSheet
	WelcomeRepoQuestionKindMachineDrift = apiv3.WelcomeRepoQuestionKindMachineDrift
	WelcomeRepoQuestionKindToReview     = apiv3.WelcomeRepoQuestionKindToReview
	WelcomeRepoQuestionKindDisputed     = apiv3.WelcomeRepoQuestionKindDisputed
	WelcomeRepoQuestionKindStale        = apiv3.WelcomeRepoQuestionKindStale
)

func inList[T comparable](v T, all []T) bool {
	for _, a := range all {
		if a == v {
			return true
		}
	}
	return false
}
