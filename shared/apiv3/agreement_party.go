package apiv3

import "slices"

type AgreementParty string

const (
	AgreementPartySeat  AgreementParty = "seat"
	AgreementPartyOwner AgreementParty = "owner"
)

func AllAgreementParties() []AgreementParty {
	return []AgreementParty{AgreementPartySeat, AgreementPartyOwner}
}

func (value AgreementParty) Valid() bool { return slices.Contains(AllAgreementParties(), value) }
