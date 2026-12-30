package apiv3

import "slices"

type CredentialLeasePurpose string

const (
	CredentialLeaseLaunch    CredentialLeasePurpose = "launch"
	CredentialLeaseWake      CredentialLeasePurpose = "wake"
	CredentialLeaseQuotaRead CredentialLeasePurpose = "quota_read"
	CredentialLeaseProbe     CredentialLeasePurpose = "probe"
)

func AllCredentialLeasePurposes() []CredentialLeasePurpose {
	return []CredentialLeasePurpose{
		CredentialLeaseLaunch,
		CredentialLeaseWake,
		CredentialLeaseQuotaRead,
		CredentialLeaseProbe,
	}
}

func (purpose CredentialLeasePurpose) Valid() bool {
	return slices.Contains(AllCredentialLeasePurposes(), purpose)
}
