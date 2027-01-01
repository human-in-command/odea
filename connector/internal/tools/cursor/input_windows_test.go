//go:build windows

package cursor

import (
	"os"
	"testing"

	"odea/connector/internal/testturn"
)

func TestPowerShellHandsTextToTheProgram(t *testing.T) {
	dir := t.TempDir()
	bin, err := testturn.WriteShim(dir, "cursor-agent")
	if err != nil {
		t.Fatal(err)
	}
	argv, psEnv, err := AgentCommand("windows", bin, Turn{Invite: testturn.Lines, Folder: dir})
	if err != nil {
		t.Fatal(err)
	}
	env := os.Environ()
	for _, pair := range psEnv {
		env = append(env, pair[0]+"="+pair[1])
	}
	testturn.RunShim(t, dir, argv, env, cleanPrompt(testturn.Lines), "--output-format")
}
