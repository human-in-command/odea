//go:build windows

package pi

import (
	"os"
	"testing"

	"odea/connector/internal/testturn"
)

func TestPowerShellHandsTextToTheProgram(t *testing.T) {
	dir := t.TempDir()
	bin, err := testturn.WriteShim(dir, "pi")
	if err != nil {
		t.Fatal(err)
	}
	argv, err := PiCommand("windows", bin, Turn{Invite: testturn.Lines, Folder: dir, SessionDir: dir, SessionID: "pi-1766000000-1"})
	if err != nil {
		t.Fatal(err)
	}
	env := os.Environ()
	argv = wrapCommand(argv, &env)
	testturn.RunShim(t, dir, argv, env, cleanPrompt(testturn.Lines), "--session-id")
}
