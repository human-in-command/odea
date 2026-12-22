package domain

import (
	"fmt"
	"io"
	"log/slog"

	"odea/shared/apiv3"
)

// SessionSecretHash is the stored SHA-256 (lowercase hex) of a session's
// secret. Only the hash is ever kept, never the secret itself.
//
// Every printing path shows a placeholder: fmt verbs (including %#v), slog
// (text and JSON) and encoding/json. Keep a SessionSecretHash in an exported
// field of its struct: fmt does not call Format on unexported fields, so an
// unexported field would print the raw value.
type SessionSecretHash string

const sessionSecretHashRedacted = "[redacted]"

// HashSessionSecret returns the hash that the server stores for secret.
func HashSessionSecret(secret apiv3.SessionSecret) SessionSecretHash {
	return SessionSecretHash(secret.Hash())
}

// String implements fmt.Stringer without the value.
func (SessionSecretHash) String() string { return sessionSecretHashRedacted }

// GoString implements fmt.GoStringer without the value.
func (SessionSecretHash) GoString() string { return sessionSecretHashRedacted }

// Format implements fmt.Formatter: every verb prints the placeholder.
func (SessionSecretHash) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, sessionSecretHashRedacted) // best-effort write to the printer
}

// LogValue implements slog.LogValuer without the value.
func (SessionSecretHash) LogValue() slog.Value {
	return slog.StringValue(sessionSecretHashRedacted)
}

// MarshalJSON writes the placeholder, so the hash never reaches the wire even
// if a struct forgets its `json:"-"` tag.
func (SessionSecretHash) MarshalJSON() ([]byte, error) {
	return []byte(`"` + sessionSecretHashRedacted + `"`), nil
}
