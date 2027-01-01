//go:build windows

package machine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"odea/connector/internal/contract"
)

const TaskName = "Odea"

const taskName = TaskName

type taskService struct{}

func (machineWindows) Service() contract.Service { return taskService{} }

var ErrNoSchtasks = errors.New("schtasks not called (ODEA_NO_SYSTEMCTL=1)")

func Schtasks(args ...string) (string, error) {
	if WithoutActivation() {
		return "", ErrNoSchtasks
	}
	c := exec.Command("schtasks", args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (taskService) Path() string {
	return filepath.Join(PersonalFolder(), ".odea", "odea-tache.xml")
}

func conhost() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "System32", "conhost.exe")
	if IsRegularFile(p) {
		return p
	}
	return ""
}

func (taskService) Text(binary string) (string, error) {
	sid, err := CurrentSID()
	if err != nil {
		return "", fmt.Errorf("unreadable user SID: %v", err)
	}
	return TaskXML(binary, sid, conhost(), filepath.Dir(filepath.Dir(binary))), nil
}

func (t taskService) Install(binary, backups string, restart bool) (string, error) {
	text, err := t.Text(binary)
	if err != nil {
		return "", err
	}
	change, err := writeIfChanged(t.Path(), string(UTF16LE(text)), backups, 0o600)
	if err != nil {
		return "", err
	}
	if WithoutActivation() {
		return "service: task " + t.Path() + " written, not imported (ODEA_NO_SYSTEMCTL=1)", nil
	}
	if out, err := Schtasks("/Create", "/TN", taskName, "/XML", t.Path(), "/F"); err != nil {
		return "", fmt.Errorf("schtasks /Create : %v (%s)", err, out)
	}
	if change || restart {
		_, _ = Schtasks("/End", "/TN", taskName)
	}
	if out, err := Schtasks("/Run", "/TN", taskName); err != nil {
		return "", fmt.Errorf("schtasks /Run : %v (%s)", err, out)
	}
	return "service: scheduled task \"" + taskName + "\" imported and started (at every logon)", nil
}

func (t taskService) Remove(backups string) (string, error) {
	line := "service: scheduled task removed"
	if !WithoutActivation() {
		_, _ = Schtasks("/End", "/TN", taskName)
		if out, err := Schtasks("/Delete", "/TN", taskName, "/F"); err != nil {
			line = "service: scheduled task missing (" + out + ")"
		}
	}
	if Exists(t.Path()) {
		if _, err := Backup(t.Path(), backups); err != nil {
			return "", err
		}
		_ = os.Remove(t.Path())
	}
	return line, nil
}

func (taskService) Start() error {
	if out, err := Schtasks("/Run", "/TN", TaskName); err != nil {
		return fmt.Errorf("schtasks /Run /TN %s: %v (%s)", TaskName, err, out)
	}
	return nil
}

func (s taskService) Restart() error {
	_, _ = Schtasks("/End", "/TN", TaskName)
	return s.Start()
}

func (taskService) State() string {
	if WithoutActivation() {
		return "service: scheduled task (status not read, ODEA_NO_SYSTEMCTL=1)"
	}
	out, err := Schtasks("/Query", "/TN", taskName, "/FO", "CSV", "/NH")
	if err != nil {
		return "service: scheduled task \"" + taskName + "\" missing"
	}
	status := TaskStatus(out)
	if status == "" {
		status = "unreadable status"
	}
	return "service: scheduled task \"" + taskName + "\" — " + status
}
