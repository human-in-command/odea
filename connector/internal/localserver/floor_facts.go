package localserver

type HostFacts struct {
	GOOS          string
	GOARCH        string
	NativeArch    string
	Is64Bit       bool
	KernelVersion string
	GlibcVersion  string
	IsMusl        bool
	IsWSL1        bool
	MacOSVersion  string
	WindowsMajor  uint32
	WindowsMinor  uint32
	WindowsBuild  uint32
}
