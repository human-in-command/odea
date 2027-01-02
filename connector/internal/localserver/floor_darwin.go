//go:build darwin

package localserver

import (
	"os/exec"
	"runtime"
	"strings"
	"time"

	"odea/connector/internal/machine"
)

func ProbeHostFacts() HostFacts {
	facts := HostFacts{
		GOOS:       "darwin",
		GOARCH:     runtime.GOARCH,
		NativeArch: runtime.GOARCH,
		Is64Bit:    runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64",
	}
	exe, err := exec.LookPath("sw_vers")
	if err == nil {
		cmd, cancel := machine.CommandWithTimeout(5*time.Second, exe, "-productVersion")
		defer cancel()
		if out, runErr := cmd.Output(); runErr == nil {
			facts.MacOSVersion = strings.TrimSpace(string(out))
		}
	}
	return facts
}
