//go:build darwin

package machine

import (
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"odea/connector/internal/contract"
)

type darwin struct{ unixMachine }

func localePath() contract.Machine { return darwin{} }

func (darwin) Name() string { return "darwin" }

func (darwin) PointerPath() contract.Pointer { return unixLink{} }

func BrowserCommand(address string) *exec.Cmd { return exec.Command("open", address) }

func (darwin) Peer(conn net.Conn) (int, int, error) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, 0, contract.NotSupported("peer of a non-Unix connection")
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	pid, uid := 0, -1
	if err := raw.Control(func(descriptor uintptr) {
		if cred, errCred := unix.GetsockoptXucred(int(descriptor), unix.SOL_LOCAL, unix.LOCAL_PEERCRED); errCred == nil {
			uid = int(cred.Uid)
		}
		if peer, errPID := unix.GetsockoptInt(int(descriptor), unix.SOL_LOCAL, unix.LOCAL_PEERPID); errPID == nil {
			pid = peer
		}
	}); err != nil {
		return 0, 0, err
	}
	return pid, uid, nil
}

// zombieState: SZOMB in <sys/proc.h>.
const zombieState = 5

func processEntry(pid int) *unix.KinfoProc {
	entry, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(entry.Proc.P_pid) != pid {
		return nil
	}
	return entry
}

// startText: the form of `ps -o lstart=` in UTC, which Claude Code writes in
// its registry on macOS.
func startText(entry *unix.KinfoProc) string {
	start := entry.Proc.P_starttime
	return time.Unix(start.Sec, 0).UTC().Format(time.ANSIC)
}

func (darwin) ProcessStart(pid int) (string, error) {
	entry := processEntry(pid)
	if entry == nil {
		return "", nil
	}
	return startText(entry), nil
}

func (darwin) ProcessAlive(pid int, start string) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	entry := processEntry(pid)
	if entry == nil || entry.Proc.P_stat == zombieState {
		return false, nil
	}
	return start == "" || strings.TrimSpace(start) == startText(entry), nil
}

func (darwin) Parent(pid int) (int, error) {
	entry := processEntry(pid)
	if entry == nil {
		return 0, os.ErrNotExist
	}
	return int(entry.Eproc.Ppid), nil
}

func (darwin) CommandLine(pid int) ([]string, error) {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, err
	}
	return parseProcArgs(raw)
}

// Zombie: finished but not yet reaped by its parent.
func Zombie(pid int) bool {
	entry := processEntry(pid)
	return entry != nil && entry.Proc.P_stat == zombieState
}

// Descendants: the children of root, theirs, and so on.
func Descendants(root int) []int {
	children := childrenByParent()
	var found []int
	seen := map[int]bool{root: true}
	for queue := []int{root}; len(queue) > 0; queue = queue[1:] {
		for _, child := range children[queue[0]] {
			if !seen[child] {
				seen[child] = true
				found = append(found, child)
				queue = append(queue, child)
			}
		}
	}
	return found
}

// Children: the direct children of parent.
func Children(parent int) []int { return childrenByParent()[parent] }

func childrenByParent() map[int][]int {
	entries, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	children := map[int][]int{}
	for index := range entries {
		parent := int(entries[index].Eproc.Ppid)
		if pid := int(entries[index].Proc.P_pid); pid > 1 {
			children[parent] = append(children[parent], pid)
		}
	}
	return children
}

func (darwin) WhyNot() map[string]string {
	return map[string]string{"odea/host.fs.browse": "macOS adapter not ported"}
}
