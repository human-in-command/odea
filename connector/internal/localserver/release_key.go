package localserver

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const ReleaseSignatureDomain = "odea-release-manifest-v1\n"

var ReleaseSigningPublicKey = "M+drvXte439vtWOA5+cJI9G4jmqjSM9ofR5rA72roe8="

func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])[:16]
}

func ParsePublicKeyBase64(encoded string) (ed25519.PublicKey, error) {
	trimmed := strings.TrimSpace(encoded)
	if trimmed == "" {
		return nil, errors.New("empty ed25519 public key")
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("decode ed25519 public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid ed25519 public key length %d (expected %d)", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

func ParseTrustedPublicKeys(encodedKeys []string) (map[string]ed25519.PublicKey, error) {
	keys := make(map[string]ed25519.PublicKey)
	for _, rawEntry := range encodedKeys {
		for _, piece := range strings.Split(rawEntry, ",") {
			trimmed := strings.TrimSpace(piece)
			if trimmed == "" {
				continue
			}
			pub, err := ParsePublicKeyBase64(trimmed)
			if err != nil {
				return nil, err
			}
			keys[KeyID(pub)] = pub
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("no release signing public key configured; refusing unverified release")
	}
	return keys, nil
}

func DefaultTrustedPublicKeys() (map[string]ed25519.PublicKey, error) {
	return ParseTrustedPublicKeys([]string{ReleaseSigningPublicKey})
}
