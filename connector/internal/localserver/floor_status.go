package localserver

type FloorStatus string

const (
	FloorSupported          FloorStatus = "supported"
	FloorUnsupportedArch    FloorStatus = "unsupported_arch"
	FloorUnsupportedKernel  FloorStatus = "unsupported_kernel"
	FloorUnsupportedGlibc   FloorStatus = "unsupported_glibc"
	FloorUnsupportedMusl    FloorStatus = "unsupported_musl"
	FloorUnsupportedWSL1    FloorStatus = "unsupported_wsl1"
	FloorUnsupportedMacOS   FloorStatus = "unsupported_macos"
	FloorUnsupportedWindows FloorStatus = "unsupported_windows"
)
