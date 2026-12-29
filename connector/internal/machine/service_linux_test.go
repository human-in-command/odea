//go:build linux

package machine

import (
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/testhome"
)

func TestSystemdServiceTextProtectsAgainstOOMD(t *testing.T) {
	home := t.TempDir()
	testhome.Set(t, home)
	text, err := (systemdService{}).Text(filepath.Join(home, ".local", "bin", "odea"))
	if err != nil {
		t.Fatalf("Text() unexpected error: %v", err)
	}
	for _, want := range []string{
		"ExecStart=%h/.local/bin/odea connector",
		"Restart=always",
		"ManagedOOMPreference=avoid",
		"WantedBy=default.target",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("unit text missing %q:\n%s", want, text)
		}
	}
	if _, err := (systemdService{}).Text(filepath.Join(home, "with space", "odea")); err == nil {
		t.Error("expected error for binary path containing a space")
	}
}
