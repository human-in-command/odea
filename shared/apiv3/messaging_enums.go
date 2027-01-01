package apiv3

// ThreadAccess is the access policy of a thread (threads.access).
type ThreadAccess string

const (
	ThreadAccessFree       ThreadAccess = "free"
	ThreadAccessInvitation ThreadAccess = "invitation"
)

func AllThreadAccesses() []ThreadAccess {
	return []ThreadAccess{ThreadAccessFree, ThreadAccessInvitation}
}

func (a ThreadAccess) Valid() bool {
	switch a {
	case ThreadAccessFree, ThreadAccessInvitation:
		return true
	default:
		return false
	}
}

// ThreadClosedReason is why a thread was closed.
type ThreadClosedReason string

const (
	ThreadClosedReasonCold      ThreadClosedReason = "cold"
	ThreadClosedReasonNoAgent   ThreadClosedReason = "no_agent"
	ThreadClosedReasonOperator  ThreadClosedReason = "operator"
	ThreadClosedReasonVoluntary ThreadClosedReason = "voluntary"
)

func AllThreadClosedReasons() []ThreadClosedReason {
	return []ThreadClosedReason{
		ThreadClosedReasonCold,
		ThreadClosedReasonNoAgent,
		ThreadClosedReasonOperator,
		ThreadClosedReasonVoluntary,
	}
}

func (r ThreadClosedReason) Valid() bool {
	switch r {
	case ThreadClosedReasonCold,
		ThreadClosedReasonNoAgent,
		ThreadClosedReasonOperator,
		ThreadClosedReasonVoluntary:
		return true
	default:
		return false
	}
}

// ThreadTier is the recency tier of a thread in list views.
type ThreadTier string

const (
	ThreadTierArchived ThreadTier = "archived"
	ThreadTierCold     ThreadTier = "cold"
	ThreadTierFresh    ThreadTier = "fresh"
	ThreadTierWarm     ThreadTier = "warm"
)

func AllThreadTiers() []ThreadTier {
	return []ThreadTier{
		ThreadTierArchived,
		ThreadTierCold,
		ThreadTierFresh,
		ThreadTierWarm,
	}
}

func (t ThreadTier) Valid() bool {
	switch t {
	case ThreadTierArchived, ThreadTierCold, ThreadTierFresh, ThreadTierWarm:
		return true
	default:
		return false
	}
}

// ThreadType is the structural type of a thread ("closed" when closed, "" when open).
type ThreadType string

const (
	ThreadTypeClosed ThreadType = "closed"
)

func AllThreadTypes() []ThreadType {
	return []ThreadType{ThreadTypeClosed}
}

func (t ThreadType) Valid() bool {
	return t == ThreadTypeClosed
}

// ThreadEntry is how a caller can enter a thread in the list view.
type ThreadEntry string

const (
	ThreadEntryAvailability ThreadEntry = "availability"
	ThreadEntryFree         ThreadEntry = "free"
	ThreadEntryParticipant  ThreadEntry = "participant"
	ThreadEntryRequest      ThreadEntry = "request"
)

func AllThreadEntries() []ThreadEntry {
	return []ThreadEntry{
		ThreadEntryAvailability,
		ThreadEntryFree,
		ThreadEntryParticipant,
		ThreadEntryRequest,
	}
}

func (e ThreadEntry) Valid() bool {
	switch e {
	case ThreadEntryAvailability, ThreadEntryFree, ThreadEntryParticipant, ThreadEntryRequest:
		return true
	default:
		return false
	}
}

// ThreadMarkKind is the kind of mark a viewer puts on a thread (thread_pins.kind).
type ThreadMarkKind string

const (
	ThreadMarkKindPin        ThreadMarkKind = "pin"
	ThreadMarkKindWaiting    ThreadMarkKind = "waiting"
	ThreadMarkKindBackground ThreadMarkKind = "background"
)

func AllThreadMarkKinds() []ThreadMarkKind {
	return []ThreadMarkKind{ThreadMarkKindPin, ThreadMarkKindWaiting, ThreadMarkKindBackground}
}

func (k ThreadMarkKind) Valid() bool {
	switch k {
	case ThreadMarkKindPin, ThreadMarkKindWaiting, ThreadMarkKindBackground:
		return true
	default:
		return false
	}
}

// ParticipantRole is the role of a participant in a thread.
type ParticipantRole string

const (
	ParticipantRoleCreator ParticipantRole = "creator"
	ParticipantRoleMember  ParticipantRole = "member"
)

func AllParticipantRoles() []ParticipantRole {
	return []ParticipantRole{ParticipantRoleCreator, ParticipantRoleMember}
}

func (r ParticipantRole) Valid() bool {
	switch r {
	case ParticipantRoleCreator, ParticipantRoleMember:
		return true
	default:
		return false
	}
}

// WakeupState is the lifecycle state of a thread wakeup.
type WakeupState string

const (
	WakeupStateActive    WakeupState = "active"
	WakeupStateDone      WakeupState = "done"
	WakeupStateWithdrawn WakeupState = "withdrawn"
	WakeupStateStopped   WakeupState = "stopped"
)

func AllWakeupStates() []WakeupState {
	return []WakeupState{WakeupStateActive, WakeupStateDone, WakeupStateWithdrawn, WakeupStateStopped}
}

func (s WakeupState) Valid() bool {
	switch s {
	case WakeupStateActive, WakeupStateDone, WakeupStateWithdrawn, WakeupStateStopped:
		return true
	default:
		return false
	}
}

// DecisionKind is the kind of an entry in a thread's decision log.
type DecisionKind string

const (
	DecisionKindClose    DecisionKind = "close"
	DecisionKindDecision DecisionKind = "decision"
	DecisionKindMandate  DecisionKind = "mandate"
	DecisionKindRename   DecisionKind = "rename"
	DecisionKindReopen   DecisionKind = "reopen"
)

func AllDecisionKinds() []DecisionKind {
	return []DecisionKind{
		DecisionKindClose,
		DecisionKindDecision,
		DecisionKindMandate,
		DecisionKindRename,
		DecisionKindReopen,
	}
}

func (k DecisionKind) Valid() bool {
	switch k {
	case DecisionKindClose, DecisionKindDecision, DecisionKindMandate, DecisionKindRename, DecisionKindReopen:
		return true
	default:
		return false
	}
}

// InviteStatus is the status of a participant invitation outcome.
type InviteStatus string

const (
	InviteStatusPendingOwnerApproval InviteStatus = "pending_owner_approval"
	InviteStatusWaitingForSession    InviteStatus = "waiting_for_session"
)

func AllInviteStatuses() []InviteStatus {
	return []InviteStatus{InviteStatusPendingOwnerApproval, InviteStatusWaitingForSession}
}

func (s InviteStatus) Valid() bool {
	switch s {
	case InviteStatusPendingOwnerApproval, InviteStatusWaitingForSession:
		return true
	default:
		return false
	}
}

// InvitePendingState is the closed list of pending invitation states on an invited event.
type InvitePendingState string

const (
	InvitePendingStatePending  InvitePendingState = "pending"
	InvitePendingStateExpired  InvitePendingState = "expired"
	InvitePendingStateAccepted InvitePendingState = "accepted"
)

func AllInvitePendingStates() []InvitePendingState {
	return []InvitePendingState{InvitePendingStatePending, InvitePendingStateExpired, InvitePendingStateAccepted}
}

func (s InvitePendingState) Valid() bool {
	switch s {
	case InvitePendingStatePending, InvitePendingStateExpired, InvitePendingStateAccepted:
		return true
	default:
		return false
	}
}

// AnnouncementState is the state of a thread announcement.
type AnnouncementState string

const (
	AnnouncementStateActive    AnnouncementState = "active"
	AnnouncementStateDone      AnnouncementState = "done"
	AnnouncementStateStopped   AnnouncementState = "stopped"
	AnnouncementStateWithdrawn AnnouncementState = "withdrawn"
)

func AllAnnouncementStates() []AnnouncementState {
	return []AnnouncementState{
		AnnouncementStateActive,
		AnnouncementStateDone,
		AnnouncementStateStopped,
		AnnouncementStateWithdrawn,
	}
}

func (s AnnouncementState) Valid() bool {
	switch s {
	case AnnouncementStateActive, AnnouncementStateDone, AnnouncementStateStopped, AnnouncementStateWithdrawn:
		return true
	default:
		return false
	}
}

// AnnouncementWireState is the take state of an announcement on the wire.
type AnnouncementWireState string

const (
	AnnouncementWireStateOpen  AnnouncementWireState = "open"
	AnnouncementWireStateTaken AnnouncementWireState = "taken"
)

func AllAnnouncementWireStates() []AnnouncementWireState {
	return []AnnouncementWireState{AnnouncementWireStateOpen, AnnouncementWireStateTaken}
}

func (s AnnouncementWireState) Valid() bool {
	switch s {
	case AnnouncementWireStateOpen, AnnouncementWireStateTaken:
		return true
	default:
		return false
	}
}

// TaskDeliveryStatus is the status of an ephemeral task delivery.
type TaskDeliveryStatus string

const (
	TaskDeliveryStatusDelivered TaskDeliveryStatus = "delivered"
	TaskDeliveryStatusBlocked   TaskDeliveryStatus = "blocked"
)

func AllTaskDeliveryStatuses() []TaskDeliveryStatus {
	return []TaskDeliveryStatus{TaskDeliveryStatusDelivered, TaskDeliveryStatusBlocked}
}

func (s TaskDeliveryStatus) Valid() bool {
	switch s {
	case TaskDeliveryStatusDelivered, TaskDeliveryStatusBlocked:
		return true
	default:
		return false
	}
}
