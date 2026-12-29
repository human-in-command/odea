package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestAccountSecretRedactedEverywhere(t *testing.T) {
	t.Parallel()
	rawSecret := "AIza" + "SyDummyUnitSecretValue987654321"
	secret := NewAccountSecret(rawSecret)
	if secret.Empty() || secret.Reveal() != rawSecret {
		t.Fatalf("Reveal mismatch or unexpectedly empty")
	}
	if !(AccountSecret{}).Empty() || (AccountSecret{}).Reveal() != "" {
		t.Fatalf("zero AccountSecret must be empty")
	}
	formatted := fmt.Sprintf("%s|%v|%#v", secret, secret, secret)
	if strings.Contains(formatted, rawSecret) {
		t.Fatalf("formatted AccountSecret leaked raw secret: %s", formatted)
	}
	marshaled, err := json.Marshal(secret)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if strings.Contains(string(marshaled), rawSecret) {
		t.Fatalf("marshaled AccountSecret leaked raw secret: %s", string(marshaled))
	}
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	logger.Info("secret check", "secret", secret)
	if strings.Contains(logBuf.String(), rawSecret) {
		t.Fatalf("logged AccountSecret leaked raw secret: %s", logBuf.String())
	}
}

func TestSignInNeededRecognizesGoogleAPIKeyRefusals(t *testing.T) {
	t.Parallel()
	cases := []string{
		`400: {"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT","details":[{"reason":"API_KEY_INVALID"}]}}`,
		`401: {"error":{"code":401,"message":"Request had invalid authentication credentials.","status":"UNAUTHENTICATED"}}`,
		`403: {"error":{"code":403,"message":"Your API key was refused or revoked."}}`,
		`authentication required: Google API key file is missing`,
	}
	for _, cause := range cases {
		if !SignInNeeded(cause) {
			t.Errorf("SignInNeeded(%q) = false, want true", cause)
		}
	}
}
