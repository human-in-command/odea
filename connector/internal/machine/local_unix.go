//go:build linux || darwin

package machine

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"odea/connector/internal/contract"
)

type unixMachine struct{ skeleton }

type flockLock struct{ f *os.File }

func (v *flockLock) Release() error {
	if v.f == nil {
		return nil
	}
	err := v.f.Close()
	v.f = nil
	return err
}

// Lock: non-blocking exclusive flock; the PID is written inside. nil, nil
// if it is already held.
func (unixMachine) Lock(path string) (contract.Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, err
	}
	_ = f.Truncate(0)
	_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	return &flockLock{f}, nil
}

// ListenLocal: an AF_UNIX socket (the folder and permissions are set by the
// local server).
func (unixMachine) ListenLocal(path string) (net.Listener, error) {
	return net.Listen("unix", path)
}
