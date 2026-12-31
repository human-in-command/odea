package apiv3

type CredentialBalance struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}
