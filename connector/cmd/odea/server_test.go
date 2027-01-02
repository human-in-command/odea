package main

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/localserver"
)

func TestServerCLIHelpAndValidation(t *testing.T) {
	var helpBuf strings.Builder
	if code := launch(nil, []string{"help", "server"}, nil, &helpBuf, &helpBuf); code != grammar.OK {
		t.Fatalf("odea help server exited %d", code)
	}
	for _, want := range []string{"install", "start", "stop", "status", "uninstall", "--purge", "--port"} {
		if !strings.Contains(helpBuf.String(), want) {
			t.Fatalf("server help missing %q", want)
		}
	}

	var unknownBuf strings.Builder
	if code := runServerWithManager([]string{"bogus"}, &unknownBuf, func(rootDir string) localserver.Manager {
		return localserver.NewManager(localserver.Dependencies{RootDir: t.TempDir()})
	}); code != grammar.USAGE {
		t.Fatalf("unknown subcommand exited %d, want USAGE (%d)", code, grammar.USAGE)
	}

	var badPortBuf strings.Builder
	if code := runServerWithManager([]string{"install", "--port", "99999"}, &badPortBuf, func(rootDir string) localserver.Manager {
		return localserver.NewManager(localserver.Dependencies{RootDir: t.TempDir()})
	}); code != grammar.USAGE {
		t.Fatalf("invalid port exited %d, want USAGE (%d)", code, grammar.USAGE)
	}
}

func TestServerCLIStatusJSONNotInstalled(t *testing.T) {
	root := t.TempDir()
	var out strings.Builder
	code := runServerWithManager([]string{"status", "--json"}, &out, func(_ string) localserver.Manager {
		return localserver.NewManager(localserver.Dependencies{RootDir: root})
	})
	if code != grammar.UNREACHABLE {
		t.Fatalf("status when not installed exited %d, want UNREACHABLE (%d)", code, grammar.UNREACHABLE)
	}
	var report localserver.StatusReport
	if err := json.Unmarshal([]byte(out.String()), &report); err != nil {
		t.Fatalf("unmarshal status json: %v (%s)", err, out.String())
	}
	if report.State != localserver.StateNotInstalled {
		t.Fatalf("status state = %q, want %q", report.State, localserver.StateNotInstalled)
	}
}
