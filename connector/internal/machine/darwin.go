//go:build darwin

package machine

import (
	"net"
	"os/exec"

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

func (darwin) WhyNot() map[string]string {
	return map[string]string{"odea/host.fs.browse": "macOS adapter not ported"}
}
