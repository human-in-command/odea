package providers

// The single lookup of a provider's key: each provider declares an ordered
// list of sources and the check of its key format, FindCredential walks it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
)

const redactedCredential = "[redacted]"

// Credential holds a secret value that cannot be printed, logged or
// serialized by accident: only Reveal gives it back. The zero value holds
// none. The value sits behind a function so that fmt cannot reach it by
// reflection either, when a Credential is an unexported field.
type Credential struct{ reveal func() string }

func newCredential(value string) Credential {
	return Credential{reveal: func() string { return value }}
}

// Reveal returns the value ("": none). Only for the call that needs it.
func (c Credential) Reveal() string {
	if c.reveal == nil {
		return ""
	}
	return c.reveal()
}

func (Credential) String() string               { return redactedCredential }
func (Credential) Format(f fmt.State, _ rune)   { _, _ = io.WriteString(f, redactedCredential) }
func (Credential) MarshalJSON() ([]byte, error) { return json.Marshal(redactedCredential) }
func (Credential) LogValue() slog.Value         { return slog.StringValue(redactedCredential) }

// CredentialState says what a lookup found.
type CredentialState string

const (
	CredentialFound CredentialState = "found"
	// CredentialAbsent: no source holds a value in the expected format.
	CredentialAbsent CredentialState = "absent"
	// CredentialUnreadable: nothing found, and a source exists but cannot be
	// read.
	CredentialUnreadable CredentialState = "unreadable"
)

// CredentialSource is one place where a key may be.
type CredentialSource struct {
	// Name says where, never what: it may be logged.
	Name string
	// Read returns the raw value ("": none there). An error other than
	// fs.ErrNotExist makes the source unreadable.
	Read func() (string, error)
}

// CredentialResult is what FindCredential found.
type CredentialResult struct {
	Value Credential
	// Source names the source that gave the value, or the first unreadable
	// one; "" when absent.
	Source string
	State  CredentialState
}

// FindCredential returns the value of the first source, in order, whose value
// passes check (which returns the cleaned value, "" to refuse it). A source
// that is missing, unreadable or refused leaves the turn to the next one.
func FindCredential(check func(string) string, sources ...CredentialSource) CredentialResult {
	result := CredentialResult{State: CredentialAbsent}
	for _, s := range sources {
		raw, err := s.Read()
		if err != nil {
			if result.State == CredentialAbsent && !errors.Is(err, fs.ErrNotExist) {
				result.State, result.Source = CredentialUnreadable, s.Name
			}
			continue
		}
		if value := check(raw); value != "" {
			return CredentialResult{Value: newCredential(value), Source: s.Name, State: CredentialFound}
		}
	}
	return result
}

// keyFormat is the check shared by the providers: one word of at most maxLen
// bytes, surrounding space removed.
func keyFormat(maxLen int) func(string) string {
	return func(raw string) string { return cleanSecret(raw, maxLen) }
}

// envSource reads the variable through getenv (nil: nothing). label is what may
// be logged: not a configured name, which a mistake could fill with the key.
func envSource(label, variable string, getenv func(string) string) CredentialSource {
	return CredentialSource{Name: label, Read: func() (string, error) {
		if getenv == nil {
			return "", nil
		}
		return getenv(variable), nil
	}}
}

// fileSource reads a whole file as the key (path "": nothing).
func fileSource(name, path string) CredentialSource {
	return parsedFileSource(name, path, func(b []byte) string { return string(b) })
}

// parsedFileSource reads the key that parse extracts from a file.
func parsedFileSource(name, path string, parse func([]byte) string) CredentialSource {
	return CredentialSource{Name: name, Read: func() (string, error) {
		if path == "" {
			return "", nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		return parse(b), nil
	}}
}

// openCodeSources is the order of the providers served through OpenCode: the
// configured environment variable, the key file, then each auth.json.
func openCodeSources(conf *config.AccountConfig, keyFile string, authPaths []string, parseAuth func([]byte) string) []CredentialSource {
	var sources []CredentialSource
	if conf != nil && !conf.Disabled && conf.EnvVar != "" {
		sources = append(sources, envSource("env_var", strings.TrimSpace(conf.EnvVar), os.Getenv))
	}
	sources = append(sources, fileSource("key_file", keyFile))
	for _, p := range authPaths {
		sources = append(sources, parsedFileSource("auth.json", p, parseAuth))
	}
	return sources
}

// openCodeKeyFile returns the key file OpenCode's configuration under home
// names, as extract finds it in opencode.json or opencode.jsonc ("": none).
func openCodeKeyFile(home string, extract func(string) string) string {
	if home == "" {
		return ""
	}
	for _, name := range []string{"opencode.json", "opencode.jsonc"} {
		b, err := os.ReadFile(filepath.Join(home, ".config", "opencode", name))
		if err != nil {
			continue
		}
		if p := extract(string(b)); p != "" {
			return machine.Expand(p)
		}
	}
	return ""
}
