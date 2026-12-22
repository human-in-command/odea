package load

import (
	"io/fs"
	"os"

	"odea/connector/internal/contract"
)

// SystemReader reads the counters of this machine.
func SystemReader() contract.LoadReader {
	return reader{procReader{os.DirFS("/")}, newNvidiaSMI()}
}

// sleepingGPU tells whether a graphics card of this machine sleeps.
func sleepingGPU() bool { return suspendedNVIDIA(os.DirFS("/sys/bus/pci/devices")) }

type procReader struct{ root fs.FS }

func (r procReader) CPU() (contract.CPUCounters, error) {
	raw, err := fs.ReadFile(r.root, "proc/stat")
	if err != nil {
		return contract.CPUCounters{}, err
	}
	return parseProcStat(string(raw))
}

func (r procReader) Memory() (contract.MemoryCounters, error) {
	raw, err := fs.ReadFile(r.root, "proc/meminfo")
	if err != nil {
		return contract.MemoryCounters{}, err
	}
	return parseMeminfo(string(raw))
}
