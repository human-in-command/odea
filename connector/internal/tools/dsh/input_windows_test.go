//go:build windows

package dsh

import (
	"os"
	"testing"

	"odea/connector/internal/testturn"
	"odea/connector/internal/tools/turnspine"
)

func TestPowerShellHandsTextToTheProgram(t *testing.T) {
	dir := t.TempDir()
	bin, err := testturn.WriteShim(dir, "dsh")
	if err != nil {
		t.Fatal(err)
	}
	argv, err := DshCommand("windows", bin, Turn{Invite: testturn.Lines, Folder: dir})
	if err != nil {
		t.Fatal(err)
	}
	env := os.Environ()
	argv = wrapCommand(argv, &env)
	testturn.RunShim(t, dir, argv, env, turnspine.CleanPrompt(testturn.Lines), "--permission-mode")
}
