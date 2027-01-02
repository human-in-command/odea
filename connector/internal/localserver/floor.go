package localserver

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	minLinuxKernelMajor   = 3
	minLinuxKernelMinor   = 2
	minLinuxGlibcMajor    = 2
	minLinuxGlibcMinor    = 28
	minMacOSMajor         = 13
	minWindowsMajor       = 10
	minWindowsAMD64Build  = 17763
	minWindowsARM64Build  = 22000
	windows11MinBuildMark = 22000
)

type FloorCheck struct {
	Status      FloorStatus
	Supported   bool
	Reason      string
	Remediation string
}

func (c FloorCheck) Error() string {
	if c.Supported {
		return ""
	}
	if c.Remediation == "" {
		return c.Reason
	}
	return c.Reason + " " + c.Remediation
}

func CheckFloor(facts HostFacts) FloorCheck {
	switch facts.GOOS {
	case "linux":
		return checkLinuxFloor(facts)
	case "darwin":
		return checkMacOSFloor(facts)
	case "windows":
		return checkWindowsFloor(facts)
	default:
		return FloorCheck{
			Status:      FloorUnsupportedArch,
			Reason:      fmt.Sprintf("This computer runs %s (%s), which is not supported for a local non-Docker Odea server.", facts.GOOS, effectiveArch(facts)),
			Remediation: "Nothing was installed. Run Odea with Docker Compose or on a supported 64-bit Linux, macOS, or Windows host.",
		}
	}
}

func effectiveArch(facts HostFacts) string {
	raw := strings.TrimSpace(facts.NativeArch)
	if raw == "" {
		raw = strings.TrimSpace(facts.GOARCH)
	}
	switch strings.ToLower(raw) {
	case "x86_64", "amd64":
		return "amd64"
	case "aarch64", "arm64":
		return "arm64"
	default:
		return strings.ToLower(raw)
	}
}

func isSupported64BitArch(facts HostFacts) bool {
	arch := effectiveArch(facts)
	if arch != "amd64" && arch != "arm64" {
		return false
	}
	return facts.Is64Bit || (facts.NativeArch == "" && (facts.GOARCH == "amd64" || facts.GOARCH == "arm64"))
}

func checkLinuxFloor(facts HostFacts) FloorCheck {
	if !isSupported64BitArch(facts) {
		return FloorCheck{
			Status:      FloorUnsupportedArch,
			Reason:      fmt.Sprintf("This computer uses Linux on %s, whereas local Odea requires 64-bit Linux (amd64 or arm64).", effectiveArch(facts)),
			Remediation: "Nothing was installed. Host Odea on a 64-bit machine or use Docker Compose.",
		}
	}
	if facts.IsWSL1 {
		return FloorCheck{
			Status:      FloorUnsupportedWSL1,
			Reason:      "Odea does not run under WSL 1 (unsupported by Go 1.27 and local PostgreSQL 17).",
			Remediation: "Nothing was installed. Upgrade your distribution to WSL 2 (wsl --set-version <distro> 2) or install Odea natively on Windows.",
		}
	}
	if kernelMajor, kernelMinor, ok := ParseMajorMinor(facts.KernelVersion); ok {
		if !versionAtLeast(kernelMajor, kernelMinor, minLinuxKernelMajor, minLinuxKernelMinor) {
			return FloorCheck{
				Status:      FloorUnsupportedKernel,
				Reason:      fmt.Sprintf("This computer runs Linux kernel %s, whereas local Odea requires Linux kernel 3.2 or newer.", facts.KernelVersion),
				Remediation: "Nothing was installed. Upgrade Linux or host Odea on another machine.",
			}
		}
	}
	if facts.IsMusl {
		return FloorCheck{
			Status:      FloorUnsupportedMusl,
			Reason:      "This computer uses the musl C library instead of glibc. Bundled Odea PostgreSQL 17 archives require glibc >= 2.28.",
			Remediation: "Nothing was installed. Use the Docker installation (docker compose up -d) or install Odea on a glibc Linux host.",
		}
	}
	glibcMajor, glibcMinor, ok := ParseMajorMinor(facts.GlibcVersion)
	if !ok {
		return FloorCheck{
			Status:      FloorUnsupportedGlibc,
			Reason:      "Could not detect a compatible glibc >= 2.28 on this Linux host.",
			Remediation: "Nothing was installed. Upgrade to Ubuntu 20.04+, Debian 11+, or RHEL/Rocky/AlmaLinux 8+, or use Docker Compose.",
		}
	}
	if !versionAtLeast(glibcMajor, glibcMinor, minLinuxGlibcMajor, minLinuxGlibcMinor) {
		return FloorCheck{
			Status:      FloorUnsupportedGlibc,
			Reason:      fmt.Sprintf("This computer runs Linux with glibc %s, whereas local Odea without Docker requires at least glibc 2.28 (Ubuntu 20.04+, Debian 11+, RHEL/Rocky/AlmaLinux 8+).", facts.GlibcVersion),
			Remediation: "Nothing was installed. Upgrade your OS, use Docker Compose (docker compose up -d), or host Odea on another machine and connect this host with odea.",
		}
	}
	return FloorCheck{Status: FloorSupported, Supported: true}
}

func checkMacOSFloor(facts HostFacts) FloorCheck {
	if !isSupported64BitArch(facts) {
		return FloorCheck{
			Status:      FloorUnsupportedArch,
			Reason:      fmt.Sprintf("This Mac uses unsupported architecture %s; Odea requires 64-bit Apple Silicon (arm64) or Intel (amd64).", effectiveArch(facts)),
			Remediation: "Nothing was installed.",
		}
	}
	major, _, ok := ParseMajorMinor(facts.MacOSVersion)
	if !ok || major < minMacOSMajor {
		detected := strings.TrimSpace(facts.MacOSVersion)
		if detected == "" {
			detected = "unknown"
		}
		return FloorCheck{
			Status:      FloorUnsupportedMacOS,
			Reason:      fmt.Sprintf("This computer runs macOS %s, whereas Odea requires macOS 13 (Ventura) or newer.", detected),
			Remediation: "Nothing was installed. Upgrade macOS, or host Odea on another machine (or with Docker) and connect this Mac as a client.",
		}
	}
	return FloorCheck{Status: FloorSupported, Supported: true}
}

func checkWindowsFloor(facts HostFacts) FloorCheck {
	arch := effectiveArch(facts)
	if !isSupported64BitArch(facts) {
		return FloorCheck{
			Status:      FloorUnsupportedWindows,
			Reason:      fmt.Sprintf("This computer runs Windows on %s, whereas Odea requires 64-bit Windows 10 (1809+) on x64 or Windows 11 on ARM64.", arch),
			Remediation: "Nothing was installed. Upgrade Windows or host Odea on another machine.",
		}
	}
	minBuild := uint32(minWindowsAMD64Build)
	if arch == "arm64" {
		minBuild = minWindowsARM64Build
	}
	supported := facts.WindowsMajor > minWindowsMajor ||
		(facts.WindowsMajor == minWindowsMajor && facts.WindowsBuild >= minBuild)
	if !supported {
		label := formatWindowsVersion(facts.WindowsMajor, facts.WindowsMinor, facts.WindowsBuild)
		return FloorCheck{
			Status:      FloorUnsupportedWindows,
			Reason:      fmt.Sprintf("This computer runs %s (%s), whereas Odea requires 64-bit Windows 10 (build 17763 / 1809+) on x64 or Windows 11 (build 22000+) on ARM64.", label, arch),
			Remediation: "Nothing was installed. Upgrade Windows or host Odea on another machine.",
		}
	}
	return FloorCheck{Status: FloorSupported, Supported: true}
}

func formatWindowsVersion(major, minor, build uint32) string {
	if major == 10 && minor == 0 && build >= windows11MinBuildMark {
		return fmt.Sprintf("Windows 11 build %d", build)
	}
	if major == 10 && minor == 0 {
		return fmt.Sprintf("Windows 10 build %d", build)
	}
	return fmt.Sprintf("Windows %d.%d build %d", major, minor, build)
}

func versionAtLeast(major, minor, minMajor, minMinor int) bool {
	if major != minMajor {
		return major > minMajor
	}
	return minor >= minMinor
}

func ParseMajorMinor(raw string) (int, int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, 0, false
	}
	start := 0
	for start < len(trimmed) && (trimmed[start] < '0' || trimmed[start] > '9') {
		start++
	}
	if start >= len(trimmed) {
		return 0, 0, false
	}
	majorEnd := start
	for majorEnd < len(trimmed) && trimmed[majorEnd] >= '0' && trimmed[majorEnd] <= '9' {
		majorEnd++
	}
	major, err := strconv.Atoi(trimmed[start:majorEnd])
	if err != nil {
		return 0, 0, false
	}
	if majorEnd >= len(trimmed) || trimmed[majorEnd] != '.' {
		return major, 0, true
	}
	minorStart := majorEnd + 1
	minorEnd := minorStart
	for minorEnd < len(trimmed) && trimmed[minorEnd] >= '0' && trimmed[minorEnd] <= '9' {
		minorEnd++
	}
	if minorEnd == minorStart {
		return major, 0, true
	}
	minor, err := strconv.Atoi(trimmed[minorStart:minorEnd])
	if err != nil {
		return 0, 0, false
	}
	return major, minor, true
}

func ParseGlibcVersion(output string) string {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "glibc ") {
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 {
				return fields[1]
			}
		}
		if strings.Contains(lower, "glibc") || strings.Contains(lower, "gnu libc") {
			fields := strings.Fields(trimmed)
			if len(fields) > 0 {
				last := fields[len(fields)-1]
				if _, _, ok := ParseMajorMinor(last); ok {
					return last
				}
			}
		}
	}
	return ""
}

func IsMuslFromLddOutput(output string) bool {
	return strings.Contains(strings.ToLower(output), "musl")
}

func DetectWSL1FromProcVersion(procVersion string) bool {
	lower := strings.ToLower(procVersion)
	if !strings.Contains(lower, "microsoft") {
		return false
	}
	if strings.Contains(lower, "wsl2") || strings.Contains(lower, "microsoft-standard") {
		return false
	}
	return true
}
