package apiv3

import "slices"

type CredentialProbeStatus string

const (
	CredentialProbeValid          CredentialProbeStatus = "valid"
	CredentialProbeRefused        CredentialProbeStatus = "refused"
	CredentialProbeExhausted      CredentialProbeStatus = "exhausted"
	CredentialProbeTransientError CredentialProbeStatus = "transient_error"
)

func AllCredentialProbeStatuses() []CredentialProbeStatus {
	return []CredentialProbeStatus{
		CredentialProbeValid,
		CredentialProbeRefused,
		CredentialProbeExhausted,
		CredentialProbeTransientError,
	}
}

func (status CredentialProbeStatus) Valid() bool {
	return slices.Contains(AllCredentialProbeStatuses(), status)
}
