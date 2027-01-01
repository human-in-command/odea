package domain

import (
	"fmt"
	"io"
	"log/slog"

	"odea/shared/apiv3"
)

// Every printing path shows a placeholder: fmt verbs (including %#v), slog and encoding/json.
// Keep a SessionSecretHash in an exported field of its struct: fmt does not call Format on unexported fields,
// so an unexported field would print the raw value.
type SessionSecretHash string

const sessionSecretHashRedacted = "[redacted]"

func HashSessionSecret(secret apiv3.SessionSecret) SessionSecretHash {
	return SessionSecretHash(secret.Hash())
}

func (SessionSecretHash) String() string { return sessionSecretHashRedacted }

func (SessionSecretHash) GoString() string { return sessionSecretHashRedacted }

func (SessionSecretHash) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, sessionSecretHashRedacted)
}

func (SessionSecretHash) LogValue() slog.Value {
	return slog.StringValue(sessionSecretHashRedacted)
}

// MarshalJSON writes the placeholder, so the hash never reaches the wire even
// if a struct forgets its `json:"-"` tag.
func (SessionSecretHash) MarshalJSON() ([]byte, error) {
	return []byte(`"` + sessionSecretHashRedacted + `"`), nil
}
