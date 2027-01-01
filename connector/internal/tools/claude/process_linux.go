//go:build linux

package claude

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// Own session: the process survives a restart of the connector.
func startDetached(cmd []string, folder string, env []string, input, output, errs string) (int, error) {
	if len(cmd) == 0 {
		return 0, errors.New("empty command")
	}
	so, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	defer so.Close()
	se, err := os.OpenFile(errs, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	defer se.Close()
	c := exec.Command(cmd[0], cmd[1:]...)
	c.Dir, c.Env, c.Stdout, c.Stderr = folder, env, so, se
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := startOn(c, input); err != nil {
		return 0, err
	}
	go func() { _ = c.Wait() }() // no zombie
	return c.Process.Pid, nil
}

// Not applicable on Linux: the control group is left through systemd-run (machine.OutsideService).
func exitJob(*exec.Cmd, bool)   {}
func jobExitRefused(error) bool { return false }

func isArgListTooLong(err error) bool { return errors.Is(err, syscall.E2BIG) }
