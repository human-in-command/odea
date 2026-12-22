package apiv3

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

// SessionSecretHeader carries the secret of a protected session on its calls.
const SessionSecretHeader = "X-Odea-Session-Secret"

const (
	// SessionSecretBytes is the number of random bytes in a secret.
	SessionSecretBytes = 32
	// SessionSecretLength is the length of a secret: base64url, no padding.
	SessionSecretLength = 43
	// SessionSecretHashLength is the length of a stored hash: SHA-256, hex.
	SessionSecretHashLength = 64

	sessionSecretRedacted = "[redacted]"
)

// ErrInvalidSessionSecret reports a value that is not a well-formed secret.
// It never carries the value.
var ErrInvalidSessionSecret = errors.New("invalid session secret")

// SessionIdentityProof says what proves the identity of a session.
type SessionIdentityProof string

const (
	// SessionProofMachineToken: no secret, the machine token alone.
	SessionProofMachineToken SessionIdentityProof = "machine_token"
	// SessionProofSessionSecret: the session's own secret on every call.
	SessionProofSessionSecret SessionIdentityProof = "session_secret"
)

// AllSessionIdentityProofs returns every SessionIdentityProof value.
func AllSessionIdentityProofs() []SessionIdentityProof {
	return []SessionIdentityProof{SessionProofMachineToken, SessionProofSessionSecret}
}

// SessionSecretOutcome is the answer of a declaration about the secret.
type SessionSecretOutcome string

const (
	// SessionSecretNone: no secret was sent, the session is not protected.
	SessionSecretNone SessionSecretOutcome = "none"
	// SessionSecretAdopted: the sent secret is now the session's secret.
	SessionSecretAdopted SessionSecretOutcome = "adopted"
	// SessionSecretKept: the session was already open, its previous secret stays valid.
	SessionSecretKept SessionSecretOutcome = "kept"
)

// AllSessionSecretOutcomes returns every SessionSecretOutcome value.
func AllSessionSecretOutcomes() []SessionSecretOutcome {
	return []SessionSecretOutcome{SessionSecretNone, SessionSecretAdopted, SessionSecretKept}
}

// SessionSecret is the secret of one session. Every printing path (fmt verbs,
// slog, errors) shows a placeholder; Reveal is the only way to read the value.
// JSON keeps the plain string because the wire needs it.
type SessionSecret string

// ParseSessionSecret validates raw: exactly 43 base64url characters that
// decode to 32 bytes and encode back to the same text.
func ParseSessionSecret(raw string) (SessionSecret, error) {
	if len(raw) != SessionSecretLength {
		return "", ErrInvalidSessionSecret
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(decoded) != SessionSecretBytes {
		return "", ErrInvalidSessionSecret
	}
	if base64.RawURLEncoding.EncodeToString(decoded) != raw {
		return "", ErrInvalidSessionSecret
	}
	return SessionSecret(raw), nil
}

// GenerateSessionSecret reads 32 bytes from random and encodes them.
func GenerateSessionSecret(random io.Reader) (SessionSecret, error) {
	buf := make([]byte, SessionSecretBytes)
	if _, err := io.ReadFull(random, buf); err != nil {
		return "", fmt.Errorf("generate session secret: %w", err)
	}
	return SessionSecret(base64.RawURLEncoding.EncodeToString(buf)), nil
}

// Reveal returns the secret itself, for the wire and the local file only.
func (s SessionSecret) Reveal() string { return string(s) }

// Hash returns the lowercase hex SHA-256 of the secret: what the server stores.
func (s SessionSecret) Hash() string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// String implements fmt.Stringer without the value.
func (SessionSecret) String() string { return sessionSecretRedacted }

// GoString implements fmt.GoStringer without the value.
func (SessionSecret) GoString() string { return sessionSecretRedacted }

// Format implements fmt.Formatter: every verb prints the placeholder.
func (SessionSecret) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, sessionSecretRedacted) // best-effort write to the printer
}

// LogValue implements slog.LogValuer without the value.
func (SessionSecret) LogValue() slog.Value { return slog.StringValue(sessionSecretRedacted) }
