package localserver

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const manifestFormatV1 = 1

type ManifestSigning struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
}

type manifestSigningEnvelope struct {
	Signing ManifestSigning `json:"signing"`
}

func verifyDetachedManifestSignature(manifestBytes []byte, sigText string, trustedKeys map[string]ed25519.PublicKey) (ed25519.PublicKey, string, error) {
	if len(trustedKeys) == 0 {
		return nil, "", errors.New("no trusted release signing keys configured; verification failed closed")
	}
	if len(manifestBytes) == 0 {
		return nil, "", errors.New("empty release manifest")
	}
	sigBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigText))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return nil, "", errors.New("invalid detached Ed25519 signature encoding")
	}

	var envelope manifestSigningEnvelope
	if err := json.Unmarshal(manifestBytes, &envelope); err != nil {
		return nil, "", fmt.Errorf("parse manifest signing header: %w", err)
	}
	if envelope.Signing.Algorithm != "ed25519" {
		return nil, "", fmt.Errorf("unsupported manifest signing algorithm %q", envelope.Signing.Algorithm)
	}
	trustedKey, ok := trustedKeys[envelope.Signing.KeyID]
	if !ok {
		return nil, "", fmt.Errorf("untrusted release signing key_id %q", envelope.Signing.KeyID)
	}

	payload := append([]byte(nil), []byte(ReleaseSignatureDomain)...)
	payload = append(payload, manifestBytes...)
	if !ed25519.Verify(trustedKey, payload, sigBytes) {
		return nil, "", errors.New("invalid Ed25519 release manifest signature")
	}

	declaredKey, err := ParsePublicKeyBase64(envelope.Signing.PublicKey)
	if err != nil || !bytes.Equal(declaredKey, trustedKey) {
		return nil, "", errors.New("manifest signing public_key does not match trusted key")
	}
	return trustedKey, envelope.Signing.KeyID, nil
}

func validateArtifactEntry(section, target string, entry ArtifactEntry) error {
	if strings.TrimSpace(entry.Filename) == "" || strings.ContainsAny(entry.Filename, `/\`) {
		return fmt.Errorf("%s.%s: invalid filename %q", section, target, entry.Filename)
	}
	if !isHexString(entry.SHA256, 64) {
		return fmt.Errorf("%s.%s: invalid sha256", section, target)
	}
	if entry.Size <= 0 || entry.Size > MaxArchiveBytes {
		return fmt.Errorf("%s.%s: invalid size %d", section, target, entry.Size)
	}
	return nil
}
