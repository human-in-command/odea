package localserver

import (
	"fmt"
	"net"
	"strconv"
)

type PortChecker interface {
	CheckAvailable(listenAddr string) error
	AllocateLoopbackPort(preferred int) (int, error)
}

type realPortChecker struct{}

func NewPortChecker() PortChecker {
	return realPortChecker{}
}

func (realPortChecker) CheckAvailable(listenAddr string) error {
	canonical, _, err := ValidateListenAddr(listenAddr)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", canonical)
	if err != nil {
		return fmt.Errorf("address %s is already in use (for example by Docker or another Odea instance); stop the other service or pass --port <port>", canonical)
	}
	_ = listener.Close()
	return nil
}

func (realPortChecker) AllocateLoopbackPort(preferred int) (int, error) {
	if preferred >= 1024 && preferred <= 65535 {
		candidate := net.JoinHostPort("127.0.0.1", strconv.Itoa(preferred))
		if listener, err := net.Listen("tcp", candidate); err == nil {
			_ = listener.Close()
			return preferred, nil
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("allocate local PostgreSQL port: %w", err)
	}
	defer func() { _ = listener.Close() }()
	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || tcpAddr.Port <= 0 {
		return 0, fmt.Errorf("allocate local PostgreSQL port: unreadable bound address")
	}
	return tcpAddr.Port, nil
}
