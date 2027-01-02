//go:build linux

package localserver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

type linuxServiceController struct{}

func NewServiceController() ServiceController {
	return linuxServiceController{}
}

func systemdUserUnitPath() string {
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		configDir = filepath.Join(machine.PersonalFolder(), ".config")
	}
	return filepath.Join(configDir, "systemd", "user", LinuxSystemdUnitName)
}

func (linuxServiceController) Available() bool {
	if machine.NoSystemctl() {
		return false
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return false
	}
	if !machine.IsDir(fmt.Sprintf("/run/user/%d/systemd", os.Getuid())) {
		return false
	}
	_, err := machine.Systemctl("show-environment")
	return err == nil
}

func (c linuxServiceController) Install(binaryPath string, layout Layout) (string, error) {
	unitText, err := RenderSystemdUnit(binaryPath, machine.PersonalFolder(), layout.Root)
	if err != nil {
		return "", err
	}
	unitPath := systemdUserUnitPath()
	if err := machine.WriteAtomic(unitPath, []byte(unitText), 0o600); err != nil {
		return "", fmt.Errorf("write %s: %w", unitPath, err)
	}
	if machine.NoSystemctl() {
		return fmt.Sprintf("systemd unit written to %s (not enabled: ODEA_NO_SYSTEMCTL=1)", unitPath), nil
	}
	if !c.Available() {
		return fmt.Sprintf("systemd unit written to %s (user systemd unavailable; auto-start not enabled)", unitPath), nil
	}
	if out, err := machine.Systemctl("daemon-reload"); err != nil {
		return "", fmt.Errorf("systemctl --user daemon-reload: %w (%s)", err, out)
	}
	if out, err := machine.Systemctl("enable", LinuxSystemdUnitName); err != nil {
		return "", fmt.Errorf("systemctl --user enable %s: %w (%s)", LinuxSystemdUnitName, err, out)
	}
	detail := fmt.Sprintf("systemd user unit enabled (%s)", unitPath)
	if linger := machine.ReadLinger(); linger == apiv3.LingerInactive {
		detail += "; linger inactive (starts on login; run 'loginctl enable-linger' to start before login)"
	}
	return detail, nil
}

func (linuxServiceController) Start() error {
	out, err := machine.Systemctl("start", LinuxSystemdUnitName)
	if err != nil {
		return fmt.Errorf("systemctl --user start %s: %w (%s)", LinuxSystemdUnitName, err, out)
	}
	return nil
}

func (linuxServiceController) Stop() error {
	if machine.NoSystemctl() {
		return nil
	}
	out, err := machine.Systemctl("stop", LinuxSystemdUnitName)
	if err != nil {
		return fmt.Errorf("systemctl --user stop %s: %w (%s)", LinuxSystemdUnitName, err, out)
	}
	return nil
}

func (c linuxServiceController) Remove(_ Layout) (string, error) {
	unitPath := systemdUserUnitPath()
	if !machine.Exists(unitPath) {
		return "no systemd unit to remove", nil
	}
	if c.Available() {
		_, _ = machine.Systemctl("disable", "--now", LinuxSystemdUnitName)
	}
	if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if c.Available() {
		_, _ = machine.Systemctl("daemon-reload")
	}
	return fmt.Sprintf("systemd user unit removed (%s)", unitPath), nil
}

func (c linuxServiceController) Status(_ Layout) (ServiceStatus, string, string) {
	unitPath := systemdUserUnitPath()
	linger := string(machine.ReadLinger())
	if !machine.Exists(unitPath) {
		return ServiceNotInstalled, unitPath, linger
	}
	if !c.Available() {
		return ServiceUnavailable, unitPath, linger
	}
	active, _ := machine.Systemctl("is-active", LinuxSystemdUnitName)
	enabled, _ := machine.Systemctl("is-enabled", LinuxSystemdUnitName)
	detail := fmt.Sprintf("%s, %s (%s)", active, enabled, unitPath)
	if active == "active" || active == "activating" {
		return ServiceInstalledRunning, detail, linger
	}
	return ServiceInstalledStopped, detail, linger
}
