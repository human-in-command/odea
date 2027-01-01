package apiv3

import "slices"

type AgreementState string

const (
	AgreementPending  AgreementState = "pending"
	AgreementAccepted AgreementState = "accepted"
	AgreementRefused  AgreementState = "refused"
	AgreementMade     AgreementState = "made"
	AgreementNotMade  AgreementState = "not_made"
)

func AllAgreementStates() []AgreementState {
	return []AgreementState{AgreementPending, AgreementAccepted, AgreementRefused, AgreementMade, AgreementNotMade}
}

func (value AgreementState) Valid() bool { return slices.Contains(AllAgreementStates(), value) }
