//go:build linux || darwin

package machine

import (
	"net"
	"os"
	"syscall"
	"testing"
)

func TestPeerOfASocketPairIsThisProcess(t *testing.T) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fds[1])
	file := os.NewFile(uintptr(fds[0]), "pair")
	defer file.Close()
	conn, err := net.FileConn(file)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	pid, uid, err := localePath().Peer(conn)
	if err != nil || pid != os.Getpid() || uid != os.Getuid() {
		t.Fatalf("Peer = %d, %d, %v; want %d, %d", pid, uid, err, os.Getpid(), os.Getuid())
	}
}
