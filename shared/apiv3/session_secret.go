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

const SessionSecretHeader = "X-Odea-Session-Secret"

const (
	SessionSecretBytes      = 32
	SessionSecretLength     = 43
	SessionSecretHashLength = 64

	sessionSecretRedacted = "[redacted]"
)

// It never carries the value, which is a secret.
var ErrInvalidSessionSecret = errors.New("invalid session secret")

// SessionIdentityProof says what proves the identity of a session.
type SessionIdentityProof string

const (
	SessionProofMachineToken  SessionIdentityProof = "machine_token"
	SessionProofSessionSecret SessionIdentityProof = "session_secret"
)

func AllSessionIdentityProofs() []SessionIdentityProof {
	return []SessionIdentityProof{SessionProofMachineToken, SessionProofSessionSecret}
}

// SessionSecretOutcome is the answer of a declaration about the secret.
type SessionSecretOutcome string

const (
	SessionSecretNone    SessionSecretOutcome = "none"
	SessionSecretAdopted SessionSecretOutcome = "adopted"
	SessionSecretKept    SessionSecretOutcome = "kept"
)

func AllSessionSecretOutcomes() []SessionSecretOutcome {
	return []SessionSecretOutcome{SessionSecretNone, SessionSecretAdopted, SessionSecretKept}
}

// SessionSecret is the secret of one session. Every printing path (fmt verbs,
// slog, errors) shows a placeholder; Reveal is the only way to read the value.
// JSON keeps the plain string because the wire needs it.
type SessionSecret string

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

func GenerateSessionSecret(random io.Reader) (SessionSecret, error) {
	buf := make([]byte, SessionSecretBytes)
	if _, err := io.ReadFull(random, buf); err != nil {
		return "", fmt.Errorf("generate session secret: %w", err)
	}
	return SessionSecret(base64.RawURLEncoding.EncodeToString(buf)), nil
}

// Reveal returns the secret itself: for the wire and the local file only.
func (s SessionSecret) Reveal() string { return string(s) }

func (s SessionSecret) Hash() string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (SessionSecret) String() string { return sessionSecretRedacted }

func (SessionSecret) GoString() string { return sessionSecretRedacted }

func (SessionSecret) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, sessionSecretRedacted) // best-effort write to the printer
}

func (SessionSecret) LogValue() slog.Value { return slog.StringValue(sessionSecretRedacted) }
