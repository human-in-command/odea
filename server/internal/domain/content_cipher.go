package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type ContentEncryptionMode string

const (
	ContentEncryptionOff ContentEncryptionMode = "off"
	ContentEncryptionOn  ContentEncryptionMode = "on"
)

func ParseContentEncryptionMode(raw string) (ContentEncryptionMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ContentEncryptionOff):
		return ContentEncryptionOff, nil
	case string(ContentEncryptionOn):
		return ContentEncryptionOn, nil
	default:
		return "", fmt.Errorf("unsupported ODEA_CONTENT_ENCRYPTION %q: expected off or on: %w", strings.TrimSpace(raw), ErrInvalidInput)
	}
}

func ValidateContentEncryption(mode ContentEncryptionMode, keyState ContentKeyState) error {
	switch mode {
	case "", ContentEncryptionOff:
		return nil
	case ContentEncryptionOn:
		if keyState != ContentKeyLasting {
			return fmt.Errorf("ODEA_CONTENT_ENCRYPTION=on requires a durable ODEA_SECRET_KEY: an ephemeral key would lose encrypted content at restart: %w", ErrInvalidInput)
		}
		return nil
	default:
		return fmt.Errorf("unsupported ODEA_CONTENT_ENCRYPTION %q: expected off or on: %w", mode, ErrInvalidInput)
	}
}

type ContentStorageForm string

const (
	ContentFormPlain     ContentStorageForm = "plain"
	ContentFormEncrypted ContentStorageForm = "encrypted"
)

// NULL content_key_id means plain text; never inferred from the text itself (#1837).
func ContentStorageFormOf(keyID *string) ContentStorageForm {
	if keyID == nil {
		return ContentFormPlain
	}
	return ContentFormEncrypted
}

type ContentScopeKind string

const (
	ContentScopeThread ContentScopeKind = "thread"
	ContentScopeOwner  ContentScopeKind = "owner"
)

type ContentScope struct {
	Table     string
	Column    string
	ScopeKind ContentScopeKind
	ScopeID   int64
}

func ThreadContentScope(table, column string, threadID int64) ContentScope {
	return ContentScope{
		Table:     table,
		Column:    column,
		ScopeKind: ContentScopeThread,
		ScopeID:   threadID,
	}
}

func OwnerContentScope(table, column string, ownerUserID int64) ContentScope {
	return ContentScope{
		Table:     table,
		Column:    column,
		ScopeKind: ContentScopeOwner,
		ScopeID:   ownerUserID,
	}
}

func isValidSQLIdentifier(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLower && c != '_' {
				return false
			}
			continue
		}
		if !isLower && !isDigit && c != '_' {
			return false
		}
	}
	return true
}

func ContentAAD(scope ContentScope) ([]byte, error) {
	if !isValidSQLIdentifier(scope.Table) {
		return nil, fmt.Errorf("invalid content scope table %q: %w", scope.Table, ErrInvalidInput)
	}
	if !isValidSQLIdentifier(scope.Column) {
		return nil, fmt.Errorf("invalid content scope column %q: %w", scope.Column, ErrInvalidInput)
	}
	switch scope.ScopeKind {
	case ContentScopeThread, ContentScopeOwner:
	default:
		return nil, fmt.Errorf("invalid content scope kind %q: %w", scope.ScopeKind, ErrInvalidInput)
	}
	if scope.ScopeID <= 0 {
		return nil, fmt.Errorf("content scope id must be positive, got %d: %w", scope.ScopeID, ErrInvalidInput)
	}
	return []byte(fmt.Sprintf("odea:content:v1:%s:%s:%s:%d", scope.Table, scope.Column, scope.ScopeKind, scope.ScopeID)), nil
}

type SealedContent struct {
	Value string
	KeyID string
}

const minSealedContentBytes = SecretNonceSizeBytes + 16

func SealContent(ring SecretKeyRing, scope ContentScope, plaintext string) (SealedContent, error) {
	aad, err := ContentAAD(scope)
	if err != nil {
		return SealedContent{}, err
	}
	env, err := sealAEAD(ring, aad, []byte(plaintext))
	if err != nil {
		return SealedContent{}, err
	}
	raw := make([]byte, 0, len(env.Nonce)+len(env.Ciphertext))
	raw = append(raw, env.Nonce...)
	raw = append(raw, env.Ciphertext...)
	return SealedContent{
		Value: base64.StdEncoding.EncodeToString(raw),
		KeyID: env.KeyID,
	}, nil
}

func OpenContent(ring SecretKeyRing, scope ContentScope, keyID, sealed string) (string, error) {
	aad, err := ContentAAD(scope)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(keyID) == "" {
		return "", fmt.Errorf("content key id is required to open encrypted content: %w", ErrInvalidInput)
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return "", fmt.Errorf("decode sealed content: %w", err)
	}
	if len(raw) < minSealedContentBytes {
		return "", errors.New("invalid sealed content length")
	}
	env := SecretEnvelope{
		Nonce:      raw[:SecretNonceSizeBytes],
		Ciphertext: raw[SecretNonceSizeBytes:],
		KeyID:      keyID,
	}
	plain, err := OpenSecret(ring, aad, env)
	if err != nil {
		return "", fmt.Errorf("open content %s.%s: %w", scope.Table, scope.Column, err)
	}
	return string(plain), nil
}

func ReencryptContent(ring SecretKeyRing, scope ContentScope, keyID, sealed string) (SealedContent, ReencryptOutcome, error) {
	plain, err := OpenContent(ring, scope, keyID, sealed)
	if err != nil {
		return SealedContent{}, ReencryptUnreadable, nil
	}
	if keyID == ring.ActiveKeyID {
		return SealedContent{}, ReencryptCurrent, nil
	}
	resealed, err := SealContent(ring, scope, plain)
	if err != nil {
		return SealedContent{}, "", err
	}
	return resealed, ReencryptResealed, nil
}

func ReadStoredContent(ring SecretKeyRing, scope ContentScope, keyID *string, stored string) (string, error) {
	if ContentStorageFormOf(keyID) == ContentFormPlain {
		return stored, nil
	}
	return OpenContent(ring, scope, *keyID, stored)
}

func WriteStoredContent(mode ContentEncryptionMode, ring SecretKeyRing, scope ContentScope, plaintext string) (string, *string, error) {
	switch mode {
	case "", ContentEncryptionOff:
		return plaintext, nil, nil
	case ContentEncryptionOn:
		sealed, err := SealContent(ring, scope, plaintext)
		if err != nil {
			return "", nil, err
		}
		keyID := sealed.KeyID
		return sealed.Value, &keyID, nil
	default:
		return "", nil, fmt.Errorf("unsupported content encryption mode %q: %w", mode, ErrInvalidInput)
	}
}

func SealContentJSON(ring SecretKeyRing, scope ContentScope, plainJSON []byte) (SealedContent, error) {
	sealed, err := SealContent(ring, scope, string(plainJSON))
	if err != nil {
		return SealedContent{}, err
	}
	encoded, err := json.Marshal(sealed.Value)
	if err != nil {
		return SealedContent{}, fmt.Errorf("encode sealed content json: %w", err)
	}
	return SealedContent{
		Value: string(encoded),
		KeyID: sealed.KeyID,
	}, nil
}

func OpenContentJSON(ring SecretKeyRing, scope ContentScope, keyID string, storedJSON []byte) ([]byte, error) {
	var encoded string
	if err := json.Unmarshal(storedJSON, &encoded); err != nil {
		return nil, fmt.Errorf("decode sealed content json: %w", err)
	}
	plain, err := OpenContent(ring, scope, keyID, encoded)
	if err != nil {
		return nil, err
	}
	return []byte(plain), nil
}

func ReadStoredContentJSON(ring SecretKeyRing, scope ContentScope, keyID *string, storedJSON []byte) ([]byte, error) {
	if ContentStorageFormOf(keyID) == ContentFormPlain {
		return storedJSON, nil
	}
	return OpenContentJSON(ring, scope, *keyID, storedJSON)
}

func WriteStoredContentJSON(mode ContentEncryptionMode, ring SecretKeyRing, scope ContentScope, plainJSON []byte) ([]byte, *string, error) {
	switch mode {
	case "", ContentEncryptionOff:
		return plainJSON, nil, nil
	case ContentEncryptionOn:
		sealed, err := SealContentJSON(ring, scope, plainJSON)
		if err != nil {
			return nil, nil, err
		}
		keyID := sealed.KeyID
		return []byte(sealed.Value), &keyID, nil
	default:
		return nil, nil, fmt.Errorf("unsupported content encryption mode %q: %w", mode, ErrInvalidInput)
	}
}

// Domain-separated 256-bit subkey for keyed search marks and fingerprints (#1837).
func DeriveSubkey(ring SecretKeyRing, keyID, purpose string) ([]byte, error) {
	if strings.TrimSpace(keyID) == "" {
		return nil, fmt.Errorf("subkey derivation requires key id: %w", ErrInvalidInput)
	}
	if strings.TrimSpace(purpose) == "" {
		return nil, fmt.Errorf("subkey derivation requires purpose: %w", ErrInvalidInput)
	}
	master, ok := ring.Keys[keyID]
	if !ok || len(master) != SecretKeySizeBytes {
		return nil, fmt.Errorf("unknown secret key id %q", keyID)
	}
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte("odea:subkey:v1:"))
	_, _ = mac.Write([]byte(purpose))
	return mac.Sum(nil), nil
}

func ContentFingerprint(ring SecretKeyRing, scope ContentScope, plaintext string) (string, error) {
	return ContentFingerprintWithKey(ring, ring.ActiveKeyID, scope, plaintext)
}

func ContentFingerprintWithKey(ring SecretKeyRing, keyID string, scope ContentScope, plaintext string) (string, error) {
	aad, err := ContentAAD(scope)
	if err != nil {
		return "", err
	}
	subkey, err := DeriveSubkey(ring, keyID, "content_fingerprint")
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, subkey)
	_, _ = mac.Write(aad)
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(plaintext))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func unkeyedContentFingerprint(scope ContentScope, plaintext string) (string, error) {
	aad, err := ContentAAD(scope)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write(aad)
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(plaintext))
	return hex.EncodeToString(h.Sum(nil)), nil
}

func LaunchBriefFingerprint(ring SecretKeyRing, threadID int64, brief string) (string, error) {
	scope := ThreadContentScope("messages", "content", threadID)
	if len(ring.Keys) == 0 {
		return unkeyedContentFingerprint(scope, brief)
	}
	return ContentFingerprint(ring, scope, brief)
}

func LaunchBriefFingerprints(ring SecretKeyRing, threadID int64, brief string) ([]string, error) {
	scope := ThreadContentScope("messages", "content", threadID)
	if len(ring.Keys) == 0 {
		fp, err := unkeyedContentFingerprint(scope, brief)
		if err != nil {
			return nil, err
		}
		return []string{fp}, nil
	}
	keyIDs := make([]string, 0, len(ring.Keys))
	for k := range ring.Keys {
		keyIDs = append(keyIDs, k)
	}
	sort.Strings(keyIDs)
	out := make([]string, 0, len(keyIDs))
	seen := make(map[string]struct{}, len(keyIDs))
	for _, keyID := range keyIDs {
		fingerprint, err := ContentFingerprintWithKey(ring, keyID, scope, brief)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[fingerprint]; dup {
			continue
		}
		seen[fingerprint] = struct{}{}
		out = append(out, fingerprint)
	}
	return out, nil
}
