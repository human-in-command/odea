package domain

type LeasableCredential struct {
	Envelope    SecretEnvelope
	Fingerprint string
}

func OpenToolAccountCredential(ring SecretKeyRing, ownerUserID, accountID int64, envelope SecretEnvelope) (APIKey, error) {
	aad, err := ToolAccountCredentialAAD(ownerUserID, accountID)
	if err != nil {
		return APIKey{}, err
	}
	plain, err := OpenSecret(ring, aad, envelope)
	if err != nil {
		return APIKey{}, err
	}
	key, ref := NewAPIKey(string(plain))
	if ref != nil {
		return APIKey{}, ref
	}
	return key, nil
}
