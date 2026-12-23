package auth

import (
	"fmt"
	"strings"
	"testing"
)

func TestAuthCredentialsFormattingMasksTokens(t *testing.T) {
	t.Parallel()
	c := NewAuthCredentials(" machine-value ", "ref", " session-value ", " interface-value ", true, " gateway-value ", "", "")

	for _, verb := range []string{"%+v", "%#v"} {
		got := fmt.Sprintf(verb, c)
		for _, token := range []string{"machine-value", "session-value", "interface-value", "gateway-value"} {
			if strings.Contains(got, token) {
				t.Errorf("%s shows %q: %s", verb, token, got)
			}
		}
	}
	if c.RawMachineToken() != "machine-value" || c.RawSessionSecret() != "session-value" || c.RawInterfaceToken() != "interface-value" || c.RawGatewayToken() != "gateway-value" {
		t.Error("the raw accessors must give the trimmed tokens")
	}
}
