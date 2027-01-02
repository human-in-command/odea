package localserver

import (
	"strings"
	"testing"
)

func TestCheckFloorLinuxCases(t *testing.T) {
	cases := []struct {
		name        string
		facts       HostFacts
		wantOK      bool
		wantStatus  FloorStatus
		wantContain string
	}{
		{
			name: "linux amd64 glibc 2.39 supported",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "amd64", NativeArch: "x86_64", Is64Bit: true,
				KernelVersion: "6.8.0-51-generic", GlibcVersion: "2.39",
			},
			wantOK: true, wantStatus: FloorSupported,
		},
		{
			name: "linux arm64 glibc 2.28 floor supported",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "arm64", NativeArch: "aarch64", Is64Bit: true,
				KernelVersion: "5.15.0", GlibcVersion: "2.28",
			},
			wantOK: true, wantStatus: FloorSupported,
		},
		{
			name: "linux glibc 2.27 refused",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "amd64", NativeArch: "x86_64", Is64Bit: true,
				KernelVersion: "5.4.0", GlibcVersion: "2.27",
			},
			wantOK: false, wantStatus: FloorUnsupportedGlibc, wantContain: "2.28",
		},
		{
			name: "linux musl refused",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "amd64", NativeArch: "x86_64", Is64Bit: true,
				KernelVersion: "6.6.0", IsMusl: true,
			},
			wantOK: false, wantStatus: FloorUnsupportedMusl, wantContain: "musl",
		},
		{
			name: "linux wsl1 refused",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "amd64", NativeArch: "x86_64", Is64Bit: true,
				KernelVersion: "4.4.0-19041-Microsoft", GlibcVersion: "2.35", IsWSL1: true,
			},
			wantOK: false, wantStatus: FloorUnsupportedWSL1, wantContain: "WSL 1",
		},
		{
			name: "linux 32-bit refused",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "386", NativeArch: "i686", Is64Bit: false,
				KernelVersion: "6.1.0", GlibcVersion: "2.36",
			},
			wantOK: false, wantStatus: FloorUnsupportedArch, wantContain: "64-bit",
		},
		{
			name: "linux old kernel refused",
			facts: HostFacts{
				GOOS: "linux", GOARCH: "amd64", NativeArch: "x86_64", Is64Bit: true,
				KernelVersion: "2.6.32", GlibcVersion: "2.28",
			},
			wantOK: false, wantStatus: FloorUnsupportedKernel, wantContain: "3.2",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckFloor(tc.facts)
			if got.Supported != tc.wantOK || got.Status != tc.wantStatus {
				t.Fatalf("CheckFloor = %+v, want ok=%v status=%s", got, tc.wantOK, tc.wantStatus)
			}
			if tc.wantContain != "" && !strings.Contains(got.Error(), tc.wantContain) {
				t.Fatalf("error %q missing %q", got.Error(), tc.wantContain)
			}
		})
	}
}

func TestCheckFloorMacOSAndWindowsCases(t *testing.T) {
	cases := []struct {
		name       string
		facts      HostFacts
		wantOK     bool
		wantStatus FloorStatus
	}{
		{
			name:       "macos 13.0 supported",
			facts:      HostFacts{GOOS: "darwin", GOARCH: "arm64", Is64Bit: true, MacOSVersion: "13.0"},
			wantOK:     true,
			wantStatus: FloorSupported,
		},
		{
			name:       "macos 12.7.6 refused",
			facts:      HostFacts{GOOS: "darwin", GOARCH: "amd64", Is64Bit: true, MacOSVersion: "12.7.6"},
			wantOK:     false,
			wantStatus: FloorUnsupportedMacOS,
		},
		{
			name:       "windows 10 1809 x64 supported",
			facts:      HostFacts{GOOS: "windows", GOARCH: "amd64", NativeArch: "amd64", Is64Bit: true, WindowsMajor: 10, WindowsBuild: 17763},
			wantOK:     true,
			wantStatus: FloorSupported,
		},
		{
			name:       "windows 10 1803 x64 refused",
			facts:      HostFacts{GOOS: "windows", GOARCH: "amd64", NativeArch: "amd64", Is64Bit: true, WindowsMajor: 10, WindowsBuild: 17134},
			wantOK:     false,
			wantStatus: FloorUnsupportedWindows,
		},
		{
			name:       "windows 10 arm64 refused",
			facts:      HostFacts{GOOS: "windows", GOARCH: "arm64", NativeArch: "arm64", Is64Bit: true, WindowsMajor: 10, WindowsBuild: 19045},
			wantOK:     false,
			wantStatus: FloorUnsupportedWindows,
		},
		{
			name:       "windows 11 arm64 supported",
			facts:      HostFacts{GOOS: "windows", GOARCH: "arm64", NativeArch: "arm64", Is64Bit: true, WindowsMajor: 10, WindowsBuild: 22000},
			wantOK:     true,
			wantStatus: FloorSupported,
		},
		{
			name:       "windows 32-bit refused",
			facts:      HostFacts{GOOS: "windows", GOARCH: "386", NativeArch: "386", Is64Bit: false, WindowsMajor: 10, WindowsBuild: 19045},
			wantOK:     false,
			wantStatus: FloorUnsupportedWindows,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckFloor(tc.facts)
			if got.Supported != tc.wantOK || got.Status != tc.wantStatus {
				t.Fatalf("CheckFloor = %+v, want ok=%v status=%s", got, tc.wantOK, tc.wantStatus)
			}
		})
	}
}

func TestFloorParsers(t *testing.T) {
	if got := ParseGlibcVersion("glibc 2.39"); got != "2.39" {
		t.Fatalf("ParseGlibcVersion(getconf) = %q, want 2.39", got)
	}
	if got := ParseGlibcVersion("ldd (Ubuntu GLIBC 2.35-0ubuntu3.8) 2.35\nCopyright"); got != "2.35" {
		t.Fatalf("ParseGlibcVersion(ldd) = %q, want 2.35", got)
	}
	if !IsMuslFromLddOutput("musl libc (x86_64)\nVersion 1.2.5") {
		t.Fatal("expected musl detection")
	}
	if !DetectWSL1FromProcVersion("Linux version 4.4.0-19041-Microsoft (Microsoft@Microsoft.com)") {
		t.Fatal("expected WSL1 detection")
	}
	if DetectWSL1FromProcVersion("Linux version 5.15.153.1-microsoft-standard-WSL2") {
		t.Fatal("WSL2 must not be flagged as WSL1")
	}
}
