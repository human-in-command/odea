package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"odea/shared/apiv3"
)

const credentialFingerprintBytes = 8

type SealedToolAccountCredential struct {
	Envelope    SecretEnvelope
	Fingerprint string
}

func ToolAccountCredentialAAD(ownerUserID, accountID int64) ([]byte, error) {
	if ownerUserID <= 0 || accountID <= 0 {
		return nil, fmt.Errorf("credential scope needs an owner and an account, got %d and %d: %w", ownerUserID, accountID, ErrInvalidInput)
	}
	return fmt.Appendf(nil, "odea:account-credential:v1:owner:%d:account:%d", ownerUserID, accountID), nil
}

func CheckCredentialKeyLasts(state ContentKeyState) *Refusal {
	if state == ContentKeyLasting {
		return nil
	}
	return Conflict(
		apiv3.CodeLastingSecretKeyRequired,
		"This server has no lasting encryption key: an API key stored now would be lost at its next restart.",
		"Set ODEA_SECRET_KEY on the server, restart it, then store the key again.",
	)
}

func SealToolAccountCredential(ring SecretKeyRing, ownerUserID, accountID int64, key APIKey) (SealedToolAccountCredential, error) {
	aad, err := ToolAccountCredentialAAD(ownerUserID, accountID)
	if err != nil {
		return SealedToolAccountCredential{}, err
	}
	envelope, err := SealSecret(ring, aad, []byte(key.Reveal()))
	if err != nil {
		return SealedToolAccountCredential{}, err
	}
	subkey, err := DeriveSubkey(ring, ring.ActiveKeyID, "account_credential_fingerprint")
	if err != nil {
		return SealedToolAccountCredential{}, err
	}
	mac := hmac.New(sha256.New, subkey)
	_, _ = mac.Write(aad)
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(key.Reveal()))
	return SealedToolAccountCredential{
		Envelope:    envelope,
		Fingerprint: hex.EncodeToString(mac.Sum(nil)[:credentialFingerprintBytes]),
	}, nil
}
