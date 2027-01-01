package load

import (
	"golang.org/x/sys/unix"

	"odea/connector/internal/contract"
)

// macOS gives processor times and used memory only through Mach calls, which need CGO: both stay absent.
func SystemReader() contract.LoadReader { return reader{sysctlReader{}, newNvidiaSMI()} }

// sleepingGPU: only Linux tells that a card sleeps.
func sleepingGPU() bool { return false }

type sysctlReader struct{}

// CPU: the processor count alone (Total 0: no usage can be computed).
func (sysctlReader) CPU() (contract.CPUCounters, error) {
	count, err := unix.SysctlUint32("hw.logicalcpu")
	if err != nil {
		return contract.CPUCounters{}, err
	}
	return contract.CPUCounters{Count: int(count)}, nil
}

func (sysctlReader) Memory() (contract.MemoryCounters, error) {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return contract.MemoryCounters{}, err
	}
	return contract.MemoryCounters{TotalBytes: int64(total)}, nil
}
