package localserver

import (
	"os"
	"strconv"
	"strings"

	"odea/connector/internal/machine"
)

type ProcessController interface {
	Alive(pid int, identity processIdentity) bool
	SignalServerStop(pid int) error
	SignalSupervisorStop(pid int) error
	ForceKill(pid int) error
	StartDetachedSupervisor(binaryPath, rootDir, logPath string) (int, error)
}

type osProcessController struct{}

func NewProcessController() ProcessController {
	return osProcessController{}
}

func (osProcessController) Alive(pid int, identity processIdentity) bool {
	if pid <= 1 {
		return false
	}
	host := machine.LocalePath()
	if alive, err := host.ProcessAlive(pid, ""); err != nil || !alive {
		return false
	}
	argv, err := host.CommandLine(pid)
	return err != nil || identity.matches(argv)
}

func (osProcessController) SignalServerStop(pid int) error {
	return signalServerGracefulStop(pid)
}

func (osProcessController) SignalSupervisorStop(pid int) error {
	return signalSupervisorGracefulStop(pid)
}

func (osProcessController) ForceKill(pid int) error {
	return forceKillProcess(pid)
}

func (osProcessController) StartDetachedSupervisor(binaryPath, rootDir, logPath string) (int, error) {
	return startDetachedSupervisor(binaryPath, rootDir, logPath)
}

func readPIDFile(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	firstLine, _, _ := strings.Cut(strings.TrimSpace(string(raw)), "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(firstLine))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

func writePIDFile(path string, pid int) error {
	return machine.WriteAtomic(path, []byte(strconv.Itoa(pid)+"\n"), 0o600)
}
