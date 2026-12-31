package domain

type StoredToolAccountCredential struct {
	AccountID   int64
	OwnerUserID int64
	Envelope    SecretEnvelope
}
