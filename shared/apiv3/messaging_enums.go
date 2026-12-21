package apiv3

// Closed lists for messaging, threads, requests, wakeups, decisions, and task delivery.

// ThreadAccess is the access policy of a thread (threads.access).
type ThreadAccess string

// Thread access policies.
const (
	ThreadAccessFree       ThreadAccess = "free"
	ThreadAccessInvitation ThreadAccess = "invitation"
)

// AllThreadAccesses returns every thread access policy.
func AllThreadAccesses() []ThreadAccess {
	return []ThreadAccess{ThreadAccessFree, ThreadAccessInvitation}
}

// Valid reports whether a is one of the closed list.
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

// Thread closed reasons.
const (
	ThreadClosedReasonCold      ThreadClosedReason = "cold"
	ThreadClosedReasonNoAgent   ThreadClosedReason = "no_agent"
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

// Thread types.
const (
	ThreadTypeClosed ThreadType = "closed"
)

// AllThreadTypes returns every non-empty thread type.
func AllThreadTypes() []ThreadType {
	return []ThreadType{ThreadTypeClosed}
}

// Valid reports whether t is one of the closed list.
func (t ThreadType) Valid() bool {
	return t == ThreadTypeClosed
}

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

// Thread mark kinds.
const (
	ThreadMarkKindPin        ThreadMarkKind = "pin"
	ThreadMarkKindWaiting    ThreadMarkKind = "waiting"
	ThreadMarkKindBackground ThreadMarkKind = "background"
)

// AllThreadMarkKinds returns every thread mark kind.
func AllThreadMarkKinds() []ThreadMarkKind {
	return []ThreadMarkKind{ThreadMarkKindPin, ThreadMarkKindWaiting, ThreadMarkKindBackground}
}

// Valid reports whether k is one of the closed list.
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

// Thread participant roles.
const (
	ParticipantRoleCreator ParticipantRole = "creator"
	ParticipantRoleMember  ParticipantRole = "member"
)

// AllParticipantRoles returns every thread participant role.
func AllParticipantRoles() []ParticipantRole {
	return []ParticipantRole{ParticipantRoleCreator, ParticipantRoleMember}
}

// Valid reports whether r is one of the closed list.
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

// Wakeup lifecycle states.
const (
	WakeupStateActive    WakeupState = "active"
	WakeupStateDone      WakeupState = "done"
	WakeupStateWithdrawn WakeupState = "withdrawn"
	WakeupStateStopped   WakeupState = "stopped"
)

// AllWakeupStates returns every wakeup lifecycle state.
func AllWakeupStates() []WakeupState {
	return []WakeupState{WakeupStateActive, WakeupStateDone, WakeupStateWithdrawn, WakeupStateStopped}
}

// Valid reports whether s is one of the closed list.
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

// Invite statuses.
const (
	InviteStatusPendingOwnerApproval InviteStatus = "pending_owner_approval"
	InviteStatusWaitingForSession    InviteStatus = "waiting_for_session"
)

// AllInviteStatuses returns every invite status.
func AllInviteStatuses() []InviteStatus {
	return []InviteStatus{InviteStatusPendingOwnerApproval, InviteStatusWaitingForSession}
}

// Valid reports whether s is one of the closed list.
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

// Pending invitation states.
const (
	InvitePendingStatePending  InvitePendingState = "pending"
	InvitePendingStateExpired  InvitePendingState = "expired"
	InvitePendingStateAccepted InvitePendingState = "accepted"
)

// AllInvitePendingStates returns every pending invitation state.
func AllInvitePendingStates() []InvitePendingState {
	return []InvitePendingState{InvitePendingStatePending, InvitePendingStateExpired, InvitePendingStateAccepted}
}

// Valid reports whether s is one of the closed list.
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

// Announcement take states.
const (
	AnnouncementWireStateOpen  AnnouncementWireState = "open"
	AnnouncementWireStateTaken AnnouncementWireState = "taken"
)

// AllAnnouncementWireStates returns every announcement take state.
func AllAnnouncementWireStates() []AnnouncementWireState {
	return []AnnouncementWireState{AnnouncementWireStateOpen, AnnouncementWireStateTaken}
}

// Valid reports whether s is one of the closed list.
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

// Task delivery statuses.
const (
	TaskDeliveryStatusDelivered TaskDeliveryStatus = "delivered"
	TaskDeliveryStatusBlocked   TaskDeliveryStatus = "blocked"
)

// AllTaskDeliveryStatuses returns every task delivery status.
func AllTaskDeliveryStatuses() []TaskDeliveryStatus {
	return []TaskDeliveryStatus{TaskDeliveryStatusDelivered, TaskDeliveryStatusBlocked}
}

// Valid reports whether s is one of the closed list.
func (s TaskDeliveryStatus) Valid() bool {
	switch s {
	case TaskDeliveryStatusDelivered, TaskDeliveryStatusBlocked:
		return true
	default:
		return false
	}
}
