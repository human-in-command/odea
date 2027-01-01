package testturn

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/tools/turnspine"
)

const Lines = Launch + "\r\nsecond line $env:PATH `x` %TEMP% \\\r\n"

func WriteShim(dir, name string) (string, error) {
	for file, body := range map[string]string{
		name + ".cmd": "@echo off\r\n",
		name + ".ps1": "[IO.File]::WriteAllText(\"$PSScriptRoot\\line\", [Environment]::CommandLine + \" \" + ($args -join \" \"))\r\n" +
			"if ($MyInvocation.ExpectingInput) { $input | & \"$PSScriptRoot\\read.cmd\" }\r\n" +
			"else { & \"$PSScriptRoot\\read.cmd\" }\r\nexit $LASTEXITCODE\r\n",
		"read.cmd": "@\"%SystemRoot%\\System32\\findstr.exe\" \"^\" > \"%~dp0got\"\r\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o700); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, name+".cmd"), nil
}

func RunShim(report interface {
	Helper()
	Fatalf(format string, args ...any)
}, dir string, argv, env []string, text, flag string) {
	report.Helper()
	for _, pair := range env {
		if strings.Contains(pair, "-marker") {
			report.Fatalf("environment %q", pair)
		}
	}
	prompt, err := turnspine.PipePrompt(filepath.Join(dir, "turns"), "shim", text)
	if err != nil {
		report.Fatalf("%v", err)
	}
	turn, err := turnspine.StartOnFiles(argv, dir, env, prompt.Input(), filepath.Join(dir, "out"), filepath.Join(dir, "err"))
	if err != nil {
		report.Fatalf("%v", err)
	}
	select {
	case <-turn.Finished():
	case <-time.After(2 * time.Minute):
		_ = turn.Stop()
		report.Fatalf("the turn did not end")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "got")); string(got) != text {
		report.Fatalf("text read %q, errors %q", got, turn.Errors())
	}
	line, err := os.ReadFile(filepath.Join(dir, "line"))
	if err != nil {
		report.Fatalf("%v", err)
	}
	if all := string(line) + " " + strings.Join(argv, " "); strings.Contains(all, "-marker") || !strings.Contains(all, flag) {
		report.Fatalf("command line %q", all)
	}
}
