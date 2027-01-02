package localserver

import (
	"context"
	"io"
	"net/http"
	"runtime"
	"time"
)

type Dependencies struct {
	GOOS        string
	GOARCH      string
	RootDir     string
	HTTPClient  *http.Client
	Runner      CommandRunner
	Ports       PortChecker
	Service     ServiceController
	Processes   ProcessController
	ProbeHost   func() HostFacts
	RandReader  io.Reader
	WaitStep    func(ctx context.Context, delay time.Duration) error
	Now         func() time.Time
	NotifyReady func(state string) error
	ResolveSelf func() (string, error)
	StartServer func(ctx context.Context, layout Layout, env []string) (int, <-chan struct{}, error)
	ProbeHealth func(ctx context.Context, listenAddr string) (bool, bool)
}

func (d Dependencies) resolvedGOOS() string {
	if d.GOOS != "" {
		return d.GOOS
	}
	return runtime.GOOS
}

func (d Dependencies) resolvedGOARCH() string {
	if d.GOARCH != "" {
		return d.GOARCH
	}
	return runtime.GOARCH
}

func (d Dependencies) resolvedTarget() string {
	return d.resolvedGOOS() + "-" + d.resolvedGOARCH()
}

func (d Dependencies) resolvedNow() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}
