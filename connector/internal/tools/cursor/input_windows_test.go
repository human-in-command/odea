//go:build windows

package cursor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/testturn"
	"odea/connector/internal/tools/turnspine"
)

func TestPowerShellHandsTextToTheProgram(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "cursor-agent.cmd")
	for name, body := range map[string]string{
		"cursor-agent.cmd": "@echo off\r\n",
		"cursor-agent.ps1": "[IO.File]::WriteAllText(\"$PSScriptRoot\\line\", [Environment]::CommandLine + \" \" + ($args -join \" \"))\r\n" +
			"& \"$PSScriptRoot\\read.cmd\"\r\nexit $LASTEXITCODE\r\n",
		"read.cmd": "@\"%SystemRoot%\\System32\\findstr.exe\" \"^\" > \"%~dp0got\"\r\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	text := testturn.Launch + "\r\nsecond line $env:PATH `x` %TEMP% \\\r\n"
	argv, psEnv, err := AgentCommand("windows", bin, Turn{Invite: text, Folder: dir})
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := turnspine.PipePrompt(filepath.Join(dir, "turns"), "cursor-1", cleanPrompt(text))
	if err != nil {
		t.Fatal(err)
	}
	env := os.Environ()
	for _, pair := range psEnv {
		if strings.Contains(pair[1], "-marker") {
			t.Fatalf("environment %q", pair)
		}
		env = append(env, pair[0]+"="+pair[1])
	}
	turn, err := turnspine.StartOnFiles(argv, dir, env, prompt.Input(), filepath.Join(dir, "out"), filepath.Join(dir, "err"))
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-turn.Finished():
	case <-time.After(2 * time.Minute):
		_ = turn.Stop()
		t.Fatal("the turn did not end")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "got")); string(got) != text {
		t.Fatalf("text read %q, errors %q", got, turn.Errors())
	}
	line, err := os.ReadFile(filepath.Join(dir, "line"))
	if err != nil {
		t.Fatal(err)
	}
	if all := string(line); strings.Contains(all, "-marker") || !strings.Contains(all, "--output-format") {
		t.Fatalf("command line %q", all)
	}
}
