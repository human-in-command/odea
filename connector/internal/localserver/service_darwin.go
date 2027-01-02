//go:build darwin

package localserver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/machine"
)

type darwinServiceController struct{}

func NewServiceController() ServiceController {
	return darwinServiceController{}
}

func launchdPlistPath() string {
	return filepath.Join(machine.PersonalFolder(), "Library", "LaunchAgents", MacOSLaunchdLabel+".plist")
}

func launchdDomain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func runLaunchctl(args ...string) (string, error) {
	cmd, cancel := machine.CommandWithTimeout(20*time.Second, "launchctl", args...)
	defer cancel()
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (darwinServiceController) Available() bool {
	if machine.WithoutActivation() {
		return false
	}
	if _, err := exec.LookPath("launchctl"); err != nil {
		return false
	}
	_, err := runLaunchctl("print", launchdDomain())
	return err == nil
}

func (c darwinServiceController) Install(binaryPath string, layout Layout) (string, error) {
	plistPath := launchdPlistPath()
	plistText := RenderLaunchdPlist(binaryPath, machine.PersonalFolder(), layout)
	if err := machine.WriteAtomic(plistPath, []byte(plistText), 0o600); err != nil {
		return "", fmt.Errorf("write %s: %w", plistPath, err)
	}
	if machine.WithoutActivation() || !c.Available() {
		return fmt.Sprintf("launchd agent written to %s (not loaded)", plistPath), nil
	}
	domain := launchdDomain()
	_, _ = runLaunchctl("bootout", domain+"/"+MacOSLaunchdLabel)
	if out, err := runLaunchctl("bootstrap", domain, plistPath); err != nil {
		return "", fmt.Errorf("launchctl bootstrap: %w (%s)", err, out)
	}
	return fmt.Sprintf("launchd agent installed (%s, starts on login)", plistPath), nil
}

func (darwinServiceController) Start() error {
	plistPath := launchdPlistPath()
	domain := launchdDomain()
	if _, err := runLaunchctl("print", domain+"/"+MacOSLaunchdLabel); err != nil {
		if out, bootErr := runLaunchctl("bootstrap", domain, plistPath); bootErr != nil {
			return fmt.Errorf("launchctl bootstrap: %w (%s)", bootErr, out)
		}
	}
	if out, err := runLaunchctl("kickstart", domain+"/"+MacOSLaunchdLabel); err != nil {
		return fmt.Errorf("launchctl kickstart: %w (%s)", err, out)
	}
	return nil
}

func (darwinServiceController) Stop() error {
	if machine.WithoutActivation() {
		return nil
	}
	_, _ = runLaunchctl("bootout", launchdDomain()+"/"+MacOSLaunchdLabel)
	return nil
}

func (c darwinServiceController) Remove(_ Layout) (string, error) {
	plistPath := launchdPlistPath()
	if !machine.Exists(plistPath) {
		return "no launchd agent to remove", nil
	}
	if c.Available() {
		_, _ = runLaunchctl("bootout", launchdDomain()+"/"+MacOSLaunchdLabel)
	}
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return fmt.Sprintf("launchd agent removed (%s)", plistPath), nil
}

func (c darwinServiceController) Status(_ Layout) (ServiceStatus, string, string) {
	plistPath := launchdPlistPath()
	if !machine.Exists(plistPath) {
		return ServiceNotInstalled, plistPath, ""
	}
	if !c.Available() {
		return ServiceUnavailable, plistPath, ""
	}
	out, err := runLaunchctl("print", launchdDomain()+"/"+MacOSLaunchdLabel)
	if err != nil {
		return ServiceInstalledStopped, plistPath, ""
	}
	if strings.Contains(out, "state = running") {
		return ServiceInstalledRunning, plistPath, ""
	}
	return ServiceInstalledStopped, plistPath, ""
}
