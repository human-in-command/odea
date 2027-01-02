//go:build windows

package localserver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"odea/connector/internal/machine"
)

type windowsServiceController struct{}

func NewServiceController() ServiceController {
	return windowsServiceController{}
}

func windowsConhostPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	candidate := filepath.Join(root, "System32", "conhost.exe")
	if machine.IsRegularFile(candidate) {
		return candidate
	}
	return ""
}

func (windowsServiceController) Available() bool {
	if machine.WithoutActivation() {
		return false
	}
	_, err := exec.LookPath("schtasks")
	return err == nil
}

func (c windowsServiceController) Install(binaryPath string, layout Layout) (string, error) {
	sid, err := machine.CurrentSID()
	if err != nil {
		return "", fmt.Errorf("read current user SID: %w", err)
	}
	xmlText, err := RenderWindowsTaskXML(binaryPath, sid, windowsConhostPath(), machine.PersonalFolder(), layout)
	if err != nil {
		return "", err
	}
	if err := machine.WriteAtomic(layout.WindowsTaskXMLPath, machine.UTF16LE(xmlText), 0o600); err != nil {
		return "", fmt.Errorf("write %s: %w", layout.WindowsTaskXMLPath, err)
	}
	if err := machine.ProtectDir(filepath.Dir(layout.WindowsTaskXMLPath)); err != nil {
		return "", err
	}
	if machine.WithoutActivation() || !c.Available() {
		return fmt.Sprintf("scheduled task XML written to %s (not imported)", layout.WindowsTaskXMLPath), nil
	}
	if out, err := machine.Schtasks("/Create", "/TN", WindowsTaskName, "/XML", layout.WindowsTaskXMLPath, "/F"); err != nil {
		return "", fmt.Errorf("schtasks /Create %s: %w (%s)", WindowsTaskName, err, out)
	}
	return fmt.Sprintf("scheduled task %q registered (starts on login)", WindowsTaskName), nil
}

func (windowsServiceController) Start() error {
	if out, err := machine.Schtasks("/Run", "/TN", WindowsTaskName); err != nil {
		return fmt.Errorf("schtasks /Run /TN %s: %w (%s)", WindowsTaskName, err, out)
	}
	return nil
}

func (windowsServiceController) Stop() error {
	if machine.WithoutActivation() {
		return nil
	}
	_, _ = machine.Schtasks("/End", "/TN", WindowsTaskName)
	return nil
}

func (c windowsServiceController) Remove(layout Layout) (string, error) {
	detail := fmt.Sprintf("scheduled task %q removed", WindowsTaskName)
	if c.Available() {
		_, _ = machine.Schtasks("/End", "/TN", WindowsTaskName)
		if out, err := machine.Schtasks("/Delete", "/TN", WindowsTaskName, "/F"); err != nil {
			detail = fmt.Sprintf("scheduled task %q absent (%s)", WindowsTaskName, out)
		}
	}
	if machine.Exists(layout.WindowsTaskXMLPath) {
		if err := os.Remove(layout.WindowsTaskXMLPath); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return detail, nil
}

func (c windowsServiceController) Status(layout Layout) (ServiceStatus, string, string) {
	if !c.Available() {
		if machine.Exists(layout.WindowsTaskXMLPath) {
			return ServiceUnavailable, layout.WindowsTaskXMLPath, ""
		}
		return ServiceNotInstalled, WindowsTaskName, ""
	}
	out, err := machine.Schtasks("/Query", "/TN", WindowsTaskName, "/FO", "CSV", "/NH")
	if err != nil {
		return ServiceNotInstalled, WindowsTaskName, ""
	}
	statusText := machine.TaskStatus(out)
	if strings.EqualFold(statusText, "Running") {
		return ServiceInstalledRunning, WindowsTaskName + " (" + statusText + ")", ""
	}
	return ServiceInstalledStopped, WindowsTaskName + " (" + statusText + ")", ""
}
