package localserver

import (
	"os"
	"strconv"
	"strings"

	"odea/connector/internal/machine"
)

type ProcessController interface {
	State(pid int, identity processIdentity) processState
	SignalServerStop(pid int) error
	SignalSupervisorStop(pid int) error
	ForceKill(pid int) error
	StartDetachedSupervisor(binaryPath, rootDir, logPath string) (int, error)
}

type osProcessController struct{}

func NewProcessController() ProcessController {
	return osProcessController{}
}

func (osProcessController) State(pid int, identity processIdentity) processState {
	if pid > 1 && ownedByAnotherUser(pid) {
		return processGone
	}
	return readProcessState(machine.LocalePath(), pid, identity)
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
