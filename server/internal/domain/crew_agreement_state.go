package domain

type CrewAgreementState string

const (
	CrewAgreementPending  CrewAgreementState = "pending"
	CrewAgreementAccepted CrewAgreementState = "accepted"
	CrewAgreementRefused  CrewAgreementState = "refused"
	CrewAgreementMade     CrewAgreementState = "made"
	CrewAgreementNotMade  CrewAgreementState = "not_made"
)

func AllCrewAgreementStates() []CrewAgreementState {
	return []CrewAgreementState{CrewAgreementPending, CrewAgreementAccepted, CrewAgreementRefused, CrewAgreementMade, CrewAgreementNotMade}
}

func (value CrewAgreementState) Valid() bool { return inList(value, AllCrewAgreementStates()) }
