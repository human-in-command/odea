package providers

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

// Secret value that cannot be printed, logged or serialized by accident: only Reveal returns it.
// It sits behind a function, so reflection cannot reach it either, even from an unexported field.
type Credential struct{ reveal func() string }

func newCredential(value string) Credential {
	return Credential{reveal: func() string { return value }}
}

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

type CredentialState string

const (
	CredentialFound      CredentialState = "found"
	CredentialAbsent     CredentialState = "absent"
	CredentialUnreadable CredentialState = "unreadable"
)

type CredentialSource struct {
	// Name says where, never what: it may be logged.
	Name string
	Read func() (string, error)
}

type CredentialResult struct {
	Value  Credential
	Source string
	State  CredentialState
}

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

func keyFormat(maxLen int) func(string) string {
	return func(raw string) string { return cleanSecret(raw, maxLen) }
}

// label is what may be logged: never a configured name, since a mistake there could hold the key itself.
func envSource(label, variable string, getenv func(string) string) CredentialSource {
	return CredentialSource{Name: label, Read: func() (string, error) {
		if getenv == nil {
			return "", nil
		}
		return getenv(variable), nil
	}}
}

func fileSource(name, path string) CredentialSource {
	return parsedFileSource(name, path, func(b []byte) string { return string(b) })
}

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
