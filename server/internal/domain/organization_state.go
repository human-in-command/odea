package domain

type OrganizationState string

const (
	OrganizationStateActive    OrganizationState = "active"
	OrganizationStateSuspended OrganizationState = "suspended"
)

func AllOrganizationStates() []OrganizationState {
	return []OrganizationState{OrganizationStateActive, OrganizationStateSuspended}
}

func (s OrganizationState) Valid() bool { return inList(s, AllOrganizationStates()) }
