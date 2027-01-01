//go:build linux

package machine

import (
	"errors"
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
		"Type=notify",
		"ExecStart=%h/.local/bin/odea connector",
		"ExecStopPost=-/bin/sh -c '[ -x %h/.local/bin/odea.precedent ] && exec %h/.local/bin/odea.precedent mettre-a-jour --apres-arret; exit 0'",
		"Restart=always",
		"RestartSec=10",
		"WatchdogSec=120s",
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

// A container without systemd: no unit is written and the refusal is the sentinel the installer reads.
func TestSystemdInstallWithoutSystemctlWritesNothing(t *testing.T) {
	home := t.TempDir()
	testhome.Set(t, home)
	t.Setenv("ODEA_NO_SYSTEMCTL", "")
	t.Setenv("PATH", t.TempDir())
	_, err := (systemdService{}).Install(filepath.Join(home, ".local", "bin", "odea"), filepath.Join(home, ".odea", "backups"), false)
	if !errors.Is(err, ErrNoServiceManager) {
		t.Fatalf("Install without systemctl: got %v, want ErrNoServiceManager", err)
	}
	if Exists((systemdService{}).Path()) {
		t.Error("no unit must be written when no service manager can load it")
	}
}
