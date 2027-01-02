package machine

import (
	"slices"
	"testing"
	"time"
)

func TestCommandWithTimeoutDoesNotInheritServerSecrets(t *testing.T) {
	t.Setenv("PGPASSWORD", "secret")
	t.Setenv("ODEA_PLAIN_SETTING", "kept")
	cmd, end := CommandWithTimeout(time.Second, "unused")
	defer end()
	if slices.Contains(cmd.Env, "PGPASSWORD=secret") {
		t.Fatal("server secret passed to an external command")
	}
	if !slices.Contains(cmd.Env, "ODEA_PLAIN_SETTING=kept") {
		t.Fatal("ordinary variable lost")
	}
}
