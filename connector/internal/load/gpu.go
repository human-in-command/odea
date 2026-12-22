package load

import (
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	gpuTimeout   = 5 * time.Second
	gpuPipeWait  = time.Second
	nvidiaPCI    = "0x10de"
	displayClass = "0x03" // PCI class of the display controllers
	mebibyte     = 1 << 20
)

var gpuQuery = []string{
	"--query-gpu=index,name,utilization.gpu,memory.used,memory.total",
	"--format=csv,noheader,nounits",
}

// reader is the contract.LoadReader of this machine: the system counters and
// nvidia-smi.
type reader struct {
	system interface {
		CPU() (contract.CPUCounters, error)
		Memory() (contract.MemoryCounters, error)
	}
	nvidia nvidiaSMI
}

func (r reader) CPU() (contract.CPUCounters, error)       { return r.system.CPU() }
func (r reader) Memory() (contract.MemoryCounters, error) { return r.system.Memory() }
func (r reader) GPUs(ctx context.Context) ([]contract.GPUCounter, error) {
	return r.nvidia.read(ctx)
}

// nvidiaSMI reads the graphics cards with nvidia-smi.
type nvidiaSMI struct {
	path     func() (string, error) // where nvidia-smi is
	run      func(ctx context.Context, path string, args []string) (string, error)
	sleeping func() bool // a card sleeps: do not wake it
}

func newNvidiaSMI() nvidiaSMI {
	return nvidiaSMI{
		path:     func() (string, error) { return exec.LookPath("nvidia-smi") },
		run:      runHidden,
		sleeping: sleepingGPU,
	}
}

// read gives nothing, without an error, when nvidia-smi is not installed or a
// card sleeps.
func (n nvidiaSMI) read(ctx context.Context) ([]contract.GPUCounter, error) {
	path, err := n.path()
	if err != nil || n.sleeping() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, gpuTimeout)
	defer cancel()
	out, err := n.run(ctx, path, gpuQuery)
	if err != nil {
		return nil, err
	}
	return parseNvidiaSMI(out)
}

func runHidden(ctx context.Context, path string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = gpuPipeWait
	hideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}

// parseNvidiaSMI: one card per line, "index, name, percent, used MiB, total
// MiB"; "[N/A]" and its like are absent values. Output without any readable
// line is an error.
func parseNvidiaSMI(out string) ([]contract.GPUCounter, error) {
	var gpus []contract.GPUCounter
	unreadable := false
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, ",")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		n := len(fields)
		if n < 5 {
			unreadable = true
			continue
		}
		index, err := strconv.Atoi(fields[0])
		// The name is required on the wire: a card without one is left out.
		name := cleanName(strings.Join(fields[1:n-3], ", "))
		if err != nil || index < 0 || name == "" {
			unreadable = true
			continue
		}
		gpu := contract.GPUCounter{Index: index, Name: name}
		if percent, err := strconv.ParseFloat(fields[n-3], 64); err == nil && apiv3.ValidMachineLoadPercent(percent) {
			gpu.Percent = &percent
		}
		gpu.MemoryUsedBytes = mebibytes(fields[n-2])
		gpu.MemoryTotalBytes = mebibytes(fields[n-1])
		if len(gpus) < apiv3.MachineLoadGPUMax {
			gpus = append(gpus, gpu)
		}
	}
	if len(gpus) == 0 && unreadable {
		return nil, errors.New("unreadable nvidia-smi output")
	}
	return gpus, nil
}

func mebibytes(field string) *int64 {
	value, err := strconv.ParseInt(field, 10, 40)
	if err != nil || value < 0 {
		return nil
	}
	value *= mebibyte
	return &value
}

// cleanName: without control characters, cut at the longest name of the wire
// ("": nothing is left, or nvidia-smi says it has none).
func cleanName(name string) string {
	if strings.HasPrefix(name, "[") {
		return ""
	}
	runes := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))))
	return strings.TrimSpace(string(runes[:min(len(runes), apiv3.MachineLoadGPUNameMaxLen)]))
}

// suspendedNVIDIA: under /sys/bus/pci/devices, one NVIDIA display card is
// runtime-suspended. nvidia-smi queries every card and would wake it.
func suspendedNVIDIA(devices fs.FS) bool {
	entries, err := fs.ReadDir(devices, ".")
	if err != nil {
		return false
	}
	read := func(name string) string {
		raw, err := fs.ReadFile(devices, name)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(raw))
	}
	for _, e := range entries {
		if read(e.Name()+"/vendor") == nvidiaPCI &&
			strings.HasPrefix(read(e.Name()+"/class"), displayClass) &&
			read(e.Name()+"/power/runtime_status") == "suspended" {
			return true
		}
	}
	return false
}
