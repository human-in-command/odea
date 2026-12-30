package contract

import "odea/shared/apiv3"

type CredentialProbe struct {
	Status  apiv3.CredentialProbeStatus
	Balance *apiv3.CredentialBalance
	Detail  string
}
