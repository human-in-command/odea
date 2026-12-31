package apiv3

type CredentialProbeResult struct {
	Status      CredentialProbeStatus `json:"status"`
	Fingerprint string                `json:"fingerprint"`
	Balance     *CredentialBalance    `json:"balance,omitempty"`
	Detail      string                `json:"detail"`
}
