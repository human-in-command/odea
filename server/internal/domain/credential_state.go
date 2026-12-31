package domain

import "odea/shared/apiv3"

type CredentialState = apiv3.CredentialState

const (
	CredentialStateAbsent            = apiv3.CredentialStateAbsent
	CredentialStateUnverified        = apiv3.CredentialStateUnverified
	CredentialStateValid             = apiv3.CredentialStateValid
	CredentialStateRevokedByProvider = apiv3.CredentialStateRevokedByProvider
	CredentialStateExhausted         = apiv3.CredentialStateExhausted
)

func AllCredentialStates() []CredentialState { return apiv3.AllCredentialStates() }
