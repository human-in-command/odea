package apiv3

import "slices"

type CredentialEntrustmentState string

const (
	CredentialEntrustmentPending  CredentialEntrustmentState = "pending"
	CredentialEntrustmentApproved CredentialEntrustmentState = "approved"
	CredentialEntrustmentRefused  CredentialEntrustmentState = "refused"
	CredentialEntrustmentExpired  CredentialEntrustmentState = "expired"
	CredentialEntrustmentDone     CredentialEntrustmentState = "done"
	CredentialEntrustmentFailed   CredentialEntrustmentState = "failed"
)

func AllCredentialEntrustmentStates() []CredentialEntrustmentState {
	return []CredentialEntrustmentState{
		CredentialEntrustmentPending,
		CredentialEntrustmentApproved,
		CredentialEntrustmentRefused,
		CredentialEntrustmentExpired,
		CredentialEntrustmentDone,
		CredentialEntrustmentFailed,
	}
}

func (state CredentialEntrustmentState) Valid() bool {
	return slices.Contains(AllCredentialEntrustmentStates(), state)
}
