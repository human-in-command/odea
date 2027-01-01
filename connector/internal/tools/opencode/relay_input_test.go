package opencode

import (
	"os"
	"testing"
)

func TestRelayPassesStandardInputOn(t *testing.T) {
	cmd := relayedRun("opencode", []string{"run"})
	if cmd.Stdin != os.Stdin {
		t.Fatalf("stdin %v", cmd.Stdin)
	}
}
