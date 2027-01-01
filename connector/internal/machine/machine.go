// A primitive a system has not ported returns contract.ErrNotSupported; the capability that needs it reports 'no', with the reason.
package machine

import (
	"errors"
	"net"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

// Under `go test`, the real machine is wrapped so tests never touch the host's service or PATH pointer.
type testMachine struct {
	contract.Machine
}

func (testMachine) Service() contract.Service     { return nil }
func (testMachine) PointerPath() contract.Pointer { return nil }

func LocalePath() contract.Machine {
	m := localePath()
	if testing.Testing() {
		return testMachine{Machine: m}
	}
	return m
}

// The publication key of the binary (`version.Target`): not System()'s architecture, which uname names (`x86_64`), not the GOARCH convention.
func BuildTarget() string { return runtime.GOOS + "-" + runtime.GOARCH }

// Python's sys.platform, for identical messages.
func Platform() string {
	switch LocalePath().Name() {
	case "windows":
		return "win32"
	default:
		return LocalePath().Name()
	}
}

// Falls back to the legacy journal path, `~/.odea/journal/odea.log`, while only that directory exists.
func agoraLogPath() string {
	base := filepath.Join(PersonalFolder(), ".odea")
	canonical := filepath.Join(base, "logs")
	legacy := filepath.Join(base, "journal")
	if !Exists(canonical) && Exists(legacy) {
		return filepath.Join(legacy, "odea.log")
	}
	return filepath.Join(canonical, "odea.log")
}

type skeleton struct{}

func (skeleton) System() contract.System {
	return contract.System{OS: runtime.GOOS, Arch: runtime.GOARCH}
}
func (skeleton) ProcessAlive(int, string) (bool, error) {
	return false, contract.NotSupported("processus_vivant")
}
func (skeleton) Parent(int) (int, error) { return 0, contract.NotSupported("parent of a process") }
func (skeleton) ProcessStart(int) (string, error) {
	return "", contract.NotSupported("process start time")
}
func (skeleton) CommandLine(int) ([]string, error) {
	return nil, contract.NotSupported("command line of a process")
}
func (skeleton) Lock(string) (contract.Lock, error) {
	return nil, contract.NotSupported("file lock")
}
func (skeleton) ListenLocal(string) (net.Listener, error) {
	return nil, contract.NotSupported("local socket (listen)")
}
func (skeleton) Peer(net.Conn) (int, int, error) {
	return 0, 0, contract.NotSupported("socket peer")
}
func (skeleton) Service() contract.Service            { return nil }
func (skeleton) InstallPathPointer() contract.Pointer { return nil }
func (skeleton) LogHint() string                      { return "" }

func (skeleton) ACLProtection() bool            { return false }
func (skeleton) GraphicalDisplay() bool         { return true }
func (skeleton) ReliableHomeVariable() bool     { return true }
func (skeleton) SystemErrorName(uintptr) string { return "" }
func (skeleton) DetachedLaunchProven() bool     { return false }

var ErrUnreadableStat = errors.New("unreadable stat")

// The name (field 2) sits between parentheses and may contain spaces and parentheses: cut at the LAST closing one.
func StatFields(line string) (name string, fields []string, err error) {
	opens := strings.IndexByte(line, '(')
	closed := strings.LastIndexByte(line, ')')
	if opens < 0 || closed < opens {
		return "", nil, ErrUnreadableStat
	}
	return line[opens+1 : closed], strings.Fields(line[closed+1:]), nil
}

func StatParent(line string) (int, error) {
	_, c, err := StatFields(line)
	if err != nil || len(c) < 2 {
		return 0, ErrUnreadableStat
	}
	return strconv.Atoi(c[1])
}

func StatStart(line string) (string, error) {
	_, c, err := StatFields(line)
	if err != nil || len(c) < 20 {
		return "", ErrUnreadableStat
	}
	return c[19], nil
}
