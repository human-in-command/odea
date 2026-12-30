package claude

import (
	"strings"
	"testing"

	"odea/connector/internal/machine"
)

func TestLaunchEnvNeverInheritsAnthropicAPIKeys(t *testing.T) {
	t.Parallel()
	base := []string{"PATH=/bin", "ANTHROPIC_API_KEY=ambient", "ANTHROPIC_AUTH_TOKEN=ambient"}
	got := machine.LaunchEnv(base, discardedEnv, nil, "")
	if joined := strings.Join(got, " "); joined != "PATH=/bin" {
		t.Fatalf("session env = %q", joined)
	}
}
