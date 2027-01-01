package domain

import "odea/shared/apiv3"

type CrewAgreementState = apiv3.AgreementState

const (
	CrewAgreementPending  = apiv3.AgreementPending
	CrewAgreementAccepted = apiv3.AgreementAccepted
	CrewAgreementRefused  = apiv3.AgreementRefused
	CrewAgreementMade     = apiv3.AgreementMade
	CrewAgreementNotMade  = apiv3.AgreementNotMade
)
