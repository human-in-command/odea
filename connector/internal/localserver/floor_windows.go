//go:build windows

package localserver

import (
	"runtime"

	"golang.org/x/sys/windows"

	"odea/connector/internal/machine"
)

func ProbeHostFacts() HostFacts {
	facts := HostFacts{
		GOOS:       "windows",
		GOARCH:     runtime.GOARCH,
		NativeArch: runtime.GOARCH,
		Is64Bit:    runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64",
	}
	if ver := windows.RtlGetVersion(); ver != nil {
		facts.WindowsMajor = ver.MajorVersion
		facts.WindowsMinor = ver.MinorVersion
		facts.WindowsBuild = ver.BuildNumber
	}
	var processArch, nativeArch uint16
	if windows.IsWow64Process2(windows.CurrentProcess(), &processArch, &nativeArch) == nil {
		if arch := machine.MachineArch(nativeArch); arch != "" {
			facts.NativeArch = arch
			facts.Is64Bit = arch == "amd64" || arch == "arm64"
		}
	}
	return facts
}
