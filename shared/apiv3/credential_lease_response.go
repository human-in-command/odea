package apiv3

type CredentialLeaseResponse struct {
	Credential  string `json:"credential"`
	Fingerprint string `json:"fingerprint"`
}
