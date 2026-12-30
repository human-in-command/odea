package domain

type InvitationState string

const (
	InvitationStatePending InvitationState = "pending"
	InvitationStateUsed    InvitationState = "used"
	InvitationStateExpired InvitationState = "expired"
	InvitationStateRevoked InvitationState = "revoked"
)

func AllInvitationStates() []InvitationState {
	return []InvitationState{InvitationStatePending, InvitationStateUsed, InvitationStateExpired, InvitationStateRevoked}
}

func (s InvitationState) Valid() bool { return inList(s, AllInvitationStates()) }
