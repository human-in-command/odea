package apiv3

import "slices"

type CredentialEntrustmentFailure string

const (
	CredentialEntrustmentFingerprintMismatch CredentialEntrustmentFailure = "fingerprint_mismatch"
	CredentialEntrustmentKeyUnreadable       CredentialEntrustmentFailure = "key_unreadable"
	CredentialEntrustmentInsecureAddress     CredentialEntrustmentFailure = "insecure_address"
	CredentialEntrustmentSubscriptionChanged CredentialEntrustmentFailure = "subscription_changed"
	CredentialEntrustmentConnectorFailed     CredentialEntrustmentFailure = "connector_failed"
)

func AllCredentialEntrustmentFailures() []CredentialEntrustmentFailure {
	return []CredentialEntrustmentFailure{
		CredentialEntrustmentFingerprintMismatch,
		CredentialEntrustmentKeyUnreadable,
		CredentialEntrustmentInsecureAddress,
		CredentialEntrustmentSubscriptionChanged,
		CredentialEntrustmentConnectorFailed,
	}
}

func (failure CredentialEntrustmentFailure) Valid() bool {
	return slices.Contains(AllCredentialEntrustmentFailures(), failure)
}
