package domain

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

const welcomeSecretHeaderLine = `-H "X-Odea-Session-Secret: $ODEA_SESSION_SECRET"`

// TestWelcomeSheetProtectedAPINamesSecretHeader checks that every curl example
// of a protected session in API form names the secret header, and that the
// access line says where the value comes from.
func TestWelcomeSheetProtectedAPINamesSecretHeader(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)
	d := baseTestWelcomeData(now)
	d.Access = "api"
	d.Session.Role = nil
	d.Identity.SessionRole = nil
	d.SecretProtected = true
	contract, ref := ParseTaskContractFromOutputSchema([]byte(`{"type": "object", "properties": {"verdict": {"type": "string"}}}`))
	if ref != nil {
		t.Fatalf("parse contract: %v", ref)
	}
	d.TaskContract = &contract

	out := RenderWelcomeSheet(d, now)
	curls := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "X-Odea-Session:") && strings.HasPrefix(strings.TrimSpace(line), "curl") {
			curls++
		}
	}
	if curls == 0 {
		t.Fatalf("expected curl examples in API form, got:\n%s", out)
	}
	if got := strings.Count(out, welcomeSecretHeaderLine); got != curls {
		t.Errorf("secret header on %d of %d curl examples:\n%s", got, curls, out)
	}
	if !strings.Contains(out, "and X-Odea-Session-Secret: the secret you sent when you declared the session") {
		t.Errorf("access line must name the secret header:\n%s", out)
	}
}

// TestWelcomeSheetUnprotectedAndCommandUnchanged checks that an unprotected
// session and the command form never mention the secret header.
func TestWelcomeSheetUnprotectedAndCommandUnchanged(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)
	for _, access := range []string{"api", "command"} {
		d := baseTestWelcomeData(now)
		d.Access = access
		plain := RenderWelcomeSheet(d, now)
		if strings.Contains(plain, "Session-Secret") {
			t.Errorf("unprotected %s sheet must not name the secret header:\n%s", access, plain)
		}
		d.SecretProtected = true
		protected := RenderWelcomeSheet(d, now)
		if access == "command" && protected != plain {
			t.Errorf("command form must not change for a protected session")
		}
	}
}

// TestWelcomeSheetNeverCarriesSecretValue checks that no hash-shaped or
// secret-shaped value appears in a protected sheet.
func TestWelcomeSheetNeverCarriesSecretValue(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)
	d := baseTestWelcomeData(now)
	d.Access = "api"
	d.SecretProtected = true
	out := RenderWelcomeSheet(d, now)
	if regexp.MustCompile(`[0-9a-f]{64}`).MatchString(out) {
		t.Errorf("sheet must not contain a SHA-256 hash:\n%s", out)
	}
}
