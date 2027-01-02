//go:build linux

package localserver

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"

	"odea/connector/internal/machine"
)

func ProbeHostFacts() HostFacts {
	facts := HostFacts{
		GOOS:    "linux",
		GOARCH:  runtime.GOARCH,
		Is64Bit: runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64",
	}
	var uts syscall.Utsname
	if syscall.Uname(&uts) == nil {
		facts.KernelVersion = utsBytesToString(uts.Release[:])
		facts.NativeArch = utsBytesToString(uts.Machine[:])
		arch := effectiveArch(facts)
		facts.Is64Bit = arch == "amd64" || arch == "arm64"
	}
	if procVer, err := os.ReadFile("/proc/version"); err == nil {
		facts.IsWSL1 = DetectWSL1FromProcVersion(string(procVer))
	}
	if out, err := runShortProbe("getconf", "GNU_LIBC_VERSION"); err == nil {
		if ver := ParseGlibcVersion(out); ver != "" {
			facts.GlibcVersion = ver
			return facts
		}
	}
	if out, _ := runShortProbe("ldd", "--version"); out != "" {
		if IsMuslFromLddOutput(out) {
			facts.IsMusl = true
		} else {
			facts.GlibcVersion = ParseGlibcVersion(out)
		}
	}
	return facts
}

func runShortProbe(name string, args ...string) (string, error) {
	exe, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	cmd, cancel := machine.CommandWithTimeout(5*time.Second, exe, args...)
	defer cancel()
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func utsBytesToString[T ~int8 | ~uint8](field []T) string {
	buf := make([]byte, 0, len(field))
	for _, elem := range field {
		if elem == 0 {
			break
		}
		buf = append(buf, byte(elem))
	}
	return string(buf)
}
