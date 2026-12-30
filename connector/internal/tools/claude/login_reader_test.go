package claude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoginReaderReadsStoredLoginAndReconnection(t *testing.T) {
	dir := t.TempDir()
	credentials := filepath.Join(dir, ".credentials.json")
	if err := os.WriteFile(credentials, []byte(`{"claudeAiOauth":{"accessToken":"x","subscriptionType":"max"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	status := filepath.Join(dir, "daemon-auth-status.json")
	if err := os.WriteFile(status, []byte(`{"status":"auth_required","since":1000}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := &Claude{}
	stored, readable := reader.ReadStoredLogin(credentials)
	if !readable || stored.Token.Reveal() != "x" || stored.Plan != "max" {
		t.Fatalf("stored login: readable=%v plan=%q", readable, stored.Plan)
	}
	if reason := reader.LoginToRedoReason(credentials); reason != "" {
		t.Fatalf("stale status taken for an alert: %q", reason)
	}
	older := time.UnixMilli(500)
	if err := os.Chtimes(credentials, older, older); err != nil {
		t.Fatal(err)
	}
	if reason := reader.LoginToRedoReason(credentials); reason != ReconnectionReason {
		t.Fatalf("reason = %q", reason)
	}
}
