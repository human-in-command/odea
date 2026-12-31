package domain

type AccessLinkState string

const (
	AccessLinkPending AccessLinkState = "pending"
	AccessLinkUsed    AccessLinkState = "used"
	AccessLinkExpired AccessLinkState = "expired"
	AccessLinkRevoked AccessLinkState = "revoked"
)

func AllAccessLinkStates() []AccessLinkState {
	return []AccessLinkState{AccessLinkPending, AccessLinkUsed, AccessLinkExpired, AccessLinkRevoked}
}

func (s AccessLinkState) Valid() bool { return inList(s, AllAccessLinkStates()) }
