package claude

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/toolupdate"
)

const (
	claudeByNPM       = "/home/u/opt/lib/node_modules/@anthropic-ai/claude-code/bin/claude.exe"
	claudeByInstaller = "/home/u/.local/share/claude/versions/2.1.0"
)

func testClaudeUpdater(resolved, url, body string, ran *[]string) updater {
	return updater{
		host: toolupdate.Host{
			GOOS:     "linux",
			Resolve:  func(string) (string, error) { return resolved, nil },
			Writable: func(string) bool { return true },
			FindNPM:  func(string) string { return "npm" },
		},
		fetch: func(asked string) ([]byte, error) {
			if asked != url {
				return nil, errors.New("unreachable")
			}
			return []byte(body), nil
		},
		run: func(name string, args ...string) error {
			*ran = append(*ran, name+" "+strings.Join(args, " "))
			return nil
		},
	}
}

func TestAvailableAndUpdate(t *testing.T) {
	npmURL := toolupdate.NPMRegistry + "/@anthropic-ai/claude-code/"
	cases := []struct {
		name, resolved, channel, url, body, installed, available, command string
	}{
		{"npm newer", claudeByNPM, latestChannel, npmURL + "latest", `{"version":"2.2.0"}`, "2.1.0", "2.2.0",
			"npm install -g --prefix /home/u/opt @anthropic-ai/claude-code@latest"},
		{"npm stable older than installed", claudeByNPM, stableChannel, npmURL + "stable", `{"version":"2.0.0"}`, "2.1.0", "2.0.0", ""},
		{"installer newer", claudeByInstaller, latestChannel, releasesURL + "latest", "2.2.0\n", "2.1.0", "2.2.0", "claude update"},
		{"installer same", claudeByInstaller, latestChannel, releasesURL + "latest", "2.1.0", "2.1.0", "2.1.0", ""},
		{"unreachable", claudeByInstaller, latestChannel, "elsewhere", "", "2.1.0", "", ""},
		{"unreadable", claudeByInstaller, latestChannel, releasesURL + "latest", "<html>", "2.1.0", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			upd := testClaudeUpdater(tc.resolved, tc.url, tc.body, &ran)
			inst := &contract.Installation{Binary: "claude", Version: tc.installed}
			got, err := upd.available(upd.locate(inst), tc.channel)
			if got != tc.available || (err == nil) != (tc.available != "") {
				t.Fatalf("available %q, %v", got, err)
			}
			if _, err := upd.update(inst, tc.channel); (err == nil) != (tc.available != "") {
				t.Fatalf("update error %v", err)
			}
			if strings.Join(ran, ";") != tc.command {
				t.Fatalf("ran %q, %q expected", ran, tc.command)
			}
		})
	}
}

func TestUpdateChannel(t *testing.T) {
	folder := t.TempDir()
	for body, want := range map[string]string{
		`{"autoUpdatesChannel":"stable"}`: stableChannel,
		`{"autoUpdatesChannel":"other"}`:  latestChannel,
		`{}`:                              latestChannel,
		`not json`:                        latestChannel,
	} {
		if err := os.WriteFile(filepath.Join(folder, "settings.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := updateChannel(folder); got != want {
			t.Errorf("%s: %q, %q expected", body, got, want)
		}
	}
}
