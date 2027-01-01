package sessionsecrets

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

const secretBytes = 32

// Must never reach a log, an error or a printed line: String, GoString, Format and LogValue hide it.
// Reveal is the only way to read it, and only where it is sent or compared.
type Secret string

const redacted = "[redacted]"

func (Secret) String() string { return redacted }

func (Secret) GoString() string { return redacted }

func (Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

func (s Secret) Reveal() string { return string(s) }

func (s Secret) Empty() bool { return s == "" }

func (s Secret) Valid() bool {
	b, err := base64.RawURLEncoding.DecodeString(string(s))
	return err == nil && len(b) == secretBytes && len(s) == base64.RawURLEncoding.EncodedLen(secretBytes)
}

var errRandom = errors.New("sessionsecrets: random source failed")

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
