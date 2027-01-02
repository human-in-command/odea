package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFakeToolVersionAndHelp(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--version"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("version exit %d", code)
	}
	if strings.TrimSpace(out.String()) != "vibe 3.1.5" {
		t.Fatalf("unexpected version output: %q", out.String())
	}

	out.Reset()
	if code := run([]string{"--help"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("help exit %d", code)
	}
	for _, flag := range []string{"--output-dir", "--model", "--thinking"} {
		if !strings.Contains(out.String(), flag) {
			t.Fatalf("help output missing %s: %q", flag, out.String())
		}
	}
}

func TestFakeToolWriteMarkerAndOnceIdempotency(t *testing.T) {
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	outDir := filepath.Join(tmp, "export")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}

	captureFile := filepath.Join(tmp, "odea-calls.txt")
	if runtime.GOOS == "windows" {
		stub := "@echo off\r\n" +
			"set /p STDIN_LINE=\r\n" +
			"echo %* :: %STDIN_LINE%>> \"" + captureFile + "\"\r\n"
		if err := os.WriteFile(filepath.Join(binDir, "odea.bat"), []byte(stub), 0o700); err != nil {
			t.Fatalf("write odea.bat: %v", err)
		}
	} else {
		stub := "#!/bin/sh\nbody=\"$(cat)\"\nprintf '%s :: %s\\n' \"$*\" \"$body\" >> \"" + captureFile + "\"\n"
		if err := os.WriteFile(filepath.Join(binDir, "odea"), []byte(stub), 0o700); err != nil {
			t.Fatalf("write odea stub: %v", err)
		}
	}

	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	prompt := "Hello E2E-DO:write:42:hello-3780"
	var out, errBuf bytes.Buffer
	code := run([]string{"--prompt", "--output-dir", outDir}, strings.NewReader(prompt), &out, &errBuf)
	if code != 0 {
		t.Fatalf("first turn exit %d", code)
	}
	var msg map[string]string
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &msg); err != nil {
		t.Fatalf("decode stdout json %q: %v", out.String(), err)
	}
	if msg["role"] != "assistant" || msg["content"] != "done" {
		t.Fatalf("unexpected stdout message: %#v", msg)
	}

	exportRaw, err := os.ReadFile(filepath.Join(outDir, "export.json"))
	if err != nil {
		t.Fatalf("read export.json: %v", err)
	}
	var exp map[string]any
	if err := json.Unmarshal(exportRaw, &exp); err != nil {
		t.Fatalf("decode export.json: %v", err)
	}
	sid, _ := exp["session_id"].(string)
	if len(sid) != 36 {
		t.Fatalf("expected uuid session_id, got %q", sid)
	}

	out.Reset()
	code = run([]string{"--prompt", "--resume", sid}, strings.NewReader(prompt), &out, &errBuf)
	if code != 0 {
		t.Fatalf("second turn exit %d", code)
	}

	callsRaw, err := os.ReadFile(captureFile)
	if err != nil {
		t.Fatalf("read capture file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(callsRaw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected exactly 1 odea write call (once idempotency), got %d: %q", len(lines), string(callsRaw))
	}
	if !strings.Contains(lines[0], "write 42") || !strings.Contains(lines[0], "reply:hello-3780") {
		t.Fatalf("unexpected odea call: %q", lines[0])
	}
}
