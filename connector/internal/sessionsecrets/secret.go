package sessionsecrets

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

// secretBytes is the number of random bytes behind one secret (43 base64url
// characters).
const secretBytes = 32

// Secret is a random value that must never reach a log, an error or a
// printed line. Its String, GoString, Format and LogValue methods all hide
// the value; Reveal is the only way to read it, at the point where it is
// really used.
type Secret string

const redacted = "[redacted]"

// String hides the value.
func (Secret) String() string { return redacted }

// GoString hides the value in %#v.
func (Secret) GoString() string { return redacted }

// Format hides the value for every fmt verb.
func (Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// LogValue hides the value in structured logs.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// Reveal returns the value. Call it only where it is sent or compared.
func (s Secret) Reveal() string { return string(s) }

// Empty reports whether there is no value.
func (s Secret) Empty() bool { return s == "" }

// Valid reports whether the value has the format produced by generate.
func (s Secret) Valid() bool {
	b, err := base64.RawURLEncoding.DecodeString(string(s))
	return err == nil && len(b) == secretBytes && len(s) == base64.RawURLEncoding.EncodedLen(secretBytes)
}

var errRandom = errors.New("sessionsecrets: random source failed")

// generate draws one secret from r (crypto/rand when nil).
func generate(r io.Reader) (Secret, error) {
	if r == nil {
		r = rand.Reader
	}
	buf := make([]byte, secretBytes)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", errRandom
	}
	return Secret(base64.RawURLEncoding.EncodeToString(buf)), nil
}
