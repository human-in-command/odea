package domain

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactedStringNeverShowsSecret(t *testing.T) {
	t.Parallel()
	const secret = "s3cr3t-token-value"
	const masked = "[REDACTED]"
	value := RedactedString(secret)

	var textLog, jsonLog bytes.Buffer
	slog.New(slog.NewTextHandler(&textLog, nil)).Info("auth", "token", value)
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("auth", "token", value)

	for name, got := range map[string]string{
		"Sprint":    fmt.Sprint(value),
		"verb v":    fmt.Sprintf("%v", value),
		"struct":    fmt.Sprintf("%+v", struct{ Token RedactedString }{value}),
		"slog text": textLog.String(),
		"slog json": jsonLog.String(),
		"verb +v":   fmt.Sprintf("%+v", value),
		"verb #v":   fmt.Sprintf("%#v", value),
		"verb s":    fmt.Sprintf("%s", value),
		"verb q":    fmt.Sprintf("%q", value),
		"verb x":    fmt.Sprintf("%x", value),
		"verb d":    fmt.Sprintf("%d", value),
		"pointer":   fmt.Sprintf("%#v", &value),
		"in struct": fmt.Sprintf("%#v", struct{ Token RedactedString }{value}),
	} {
		if !strings.Contains(got, masked) || strings.Contains(got, secret) {
			t.Errorf("%s: got %q, want the secret masked", name, got)
		}
	}
}
