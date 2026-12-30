package apiv3

import "slices"

type CredentialState string

const (
	CredentialStateAbsent            CredentialState = "absent"
	CredentialStateUnverified        CredentialState = "unverified"
	CredentialStateValid             CredentialState = "valid"
	CredentialStateRevokedByProvider CredentialState = "revoked_by_provider"
	CredentialStateExhausted         CredentialState = "exhausted"
)

func AllCredentialStates() []CredentialState {
	return []CredentialState{
		CredentialStateAbsent,
		CredentialStateUnverified,
		CredentialStateValid,
		CredentialStateRevokedByProvider,
		CredentialStateExhausted,
	}
}

func (state CredentialState) Valid() bool { return slices.Contains(AllCredentialStates(), state) }
