package mcpconf

import (
	"runtime"
	"strings"
	"testing"
)

func TestHeadersHelperDoesNotSeeServerSecrets(t *testing.T) {
	t.Setenv("ODEA_SECRET_KEY", "server-key-value")
	t.Setenv("PGPASSWORD", "database-password-value")
	t.Setenv("ODEA_PLAIN_SETTING", "plain-value")
	helper := `printf '{"key":"%s","password":"%s","plain":"%s"}' "$ODEA_SECRET_KEY" "$PGPASSWORD" "$ODEA_PLAIN_SETTING"`
	if runtime.GOOS == "windows" {
		helper = `echo {"key":"%ODEA_SECRET_KEY%","password":"%PGPASSWORD%","plain":"%ODEA_PLAIN_SETTING%"}`
	}
	headers, err := RunHelper(t.TempDir(), helper)
	if err != nil {
		t.Fatalf("RunHelper: %v", err)
	}
	if headers["plain"] != "plain-value" {
		t.Fatalf("ordinary variable = %q, want it passed to the helper", headers["plain"])
	}
	if strings.Contains(headers["key"], "server-key-value") || strings.Contains(headers["password"], "database-password-value") {
		t.Fatal("the headers helper received a server secret")
	}
}
