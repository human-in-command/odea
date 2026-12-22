package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

// fixedSecret returns a well-formed secret built from fixed bytes, so the test
// does not depend on the random source.
func fixedSecret(t *testing.T) apiv3.SessionSecret {
	t.Helper()
	secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{7}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	return secret
}

// secretPrinters renders value through every path that can reach a log, an
// error message or the wire. Each entry is checked against the secret material.
func secretPrinters(t *testing.T, value any) map[string]string {
	t.Helper()
	var textLog, jsonLog bytes.Buffer
	slog.New(slog.NewTextHandler(&textLog, nil)).Info("session", "value", value)
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("session", "value", value)
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return map[string]string{
		"Sprint":    fmt.Sprint(value),
		"%v":        fmt.Sprintf("%v", value),
		"%+v":       fmt.Sprintf("%+v", value),
		"%#v":       fmt.Sprintf("%#v", value),
		"%s":        fmt.Sprintf("%s", value),
		"%q":        fmt.Sprintf("%q", value),
		"%x":        fmt.Sprintf("%x", value),
		"slog text": textLog.String(),
		"slog json": jsonLog.String(),
		"json":      string(encoded),
	}
}

func TestSessionSecretHashNeverPrinted(t *testing.T) {
	t.Parallel()
	secret := fixedSecret(t)
	hash := HashSessionSecret(secret)
	if len(hash) != apiv3.SessionSecretHashLength {
		t.Fatalf("hash length = %d, want %d", len(hash), apiv3.SessionSecretHashLength)
	}

	detail := SessionDetail{
		Session:   Session{ID: 1, Code: "abcde", WakeMode: WakeModePoll, StartedAt: time.Unix(0, 0).UTC(), SecretHash: hash},
		AgentName: "agent",
	}
	for name, got := range secretPrinters(t, detail) {
		if strings.Contains(got, string(hash)) || strings.Contains(got, secret.Reveal()) {
			t.Errorf("SessionDetail via %s leaks secret material: %q", name, got)
		}
	}
	for name, got := range secretPrinters(t, detail.Session) {
		if strings.Contains(got, string(hash)) || strings.Contains(got, secret.Reveal()) {
			t.Errorf("Session via %s leaks secret material: %q", name, got)
		}
	}
	for name, got := range secretPrinters(t, hash) {
		if strings.Contains(got, string(hash)) {
			t.Errorf("SessionSecretHash via %s leaks the hash: %q", name, got)
		}
	}
}

func TestSessionSecretHashPlaceholderIsPrinted(t *testing.T) {
	t.Parallel()
	hash := HashSessionSecret(fixedSecret(t))
	detail := SessionDetail{Session: Session{ID: 2, SecretHash: hash}}

	// The field is present and shows the placeholder, so a reader can tell a
	// protected session from an unprotected one.
	if got := fmt.Sprintf("%+v", detail); !strings.Contains(got, "SecretHash:"+sessionSecretHashRedacted) {
		t.Errorf("%%+v = %q, want the SecretHash placeholder", got)
	}
	var textLog bytes.Buffer
	slog.New(slog.NewTextHandler(&textLog, nil)).Info("session", "value", detail)
	if !strings.Contains(textLog.String(), sessionSecretHashRedacted) {
		t.Errorf("slog text = %q, want the placeholder", textLog.String())
	}
}

func TestSessionSecretHashOmittedFromJSONObject(t *testing.T) {
	t.Parallel()
	hash := HashSessionSecret(fixedSecret(t))
	encoded, err := json.Marshal(Session{ID: 3, SecretHash: hash})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if strings.Contains(string(encoded), "SecretHash") || strings.Contains(string(encoded), string(hash)) {
		t.Errorf("session JSON carries the hash field: %s", encoded)
	}
}

func TestHashSessionSecretIsStableAndNotTheSecret(t *testing.T) {
	t.Parallel()
	secret := fixedSecret(t)
	first := HashSessionSecret(secret)
	if second := HashSessionSecret(secret); first != second {
		t.Fatalf("hash is not stable: %q != %q", first, second)
	}
	if string(first) == secret.Reveal() {
		t.Fatal("hash equals the secret")
	}
}
