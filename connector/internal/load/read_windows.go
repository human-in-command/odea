package load

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"odea/connector/internal/contract"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
)

// memoryStatusEx is MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// SystemReader reads the counters of this machine.
func SystemReader() contract.LoadReader { return reader{windowsReader{}, newNvidiaSMI()} }

// sleepingGPU: only Linux tells that a card sleeps.
func sleepingGPU() bool { return false }

type windowsReader struct{}

// CPU: the kernel time of GetSystemTimes includes the idle time.
func (windowsReader) CPU() (contract.CPUCounters, error) {
	var idle, kernel, user windows.Filetime
	if ok, _, err := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user))); ok == 0 {
		return contract.CPUCounters{}, fmt.Errorf("GetSystemTimes: %w", err)
	}
	ticks := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	total := ticks(kernel) + ticks(user)
	if ticks(idle) > total {
		return contract.CPUCounters{}, errUnreadable
	}
	return contract.CPUCounters{
		Busy:  total - ticks(idle),
		Total: total,
		Count: int(windows.GetActiveProcessorCount(windows.ALL_PROCESSOR_GROUPS)),
	}, nil
}

func (windowsReader) Memory() (contract.MemoryCounters, error) {
	status := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if ok, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return contract.MemoryCounters{}, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	if status.TotalPhys == 0 || status.AvailPhys > status.TotalPhys {
		return contract.MemoryCounters{}, errUnreadable
	}
	used := int64(status.TotalPhys - status.AvailPhys)
	return contract.MemoryCounters{UsedBytes: &used, TotalBytes: int64(status.TotalPhys)}, nil
}
