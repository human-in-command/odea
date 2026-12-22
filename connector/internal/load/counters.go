// Package load reads the load of the machine — processor, memory, graphics
// cards — and folds the readings into one value per UTC minute. The system
// counters are read without starting a process. An unreadable value is absent,
// never zero.
package load

import (
	"errors"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
)

var errUnreadable = errors.New("unreadable counters")

// parseProcStat: the first line of /proc/stat ("cpu user nice system idle
// iowait irq softirq steal guest guest_nice"), idle and iowait being idle time.
// guest is already part of user: only the first eight columns are added. The
// processors are counted from the "cpuN" lines.
func parseProcStat(text string) (contract.CPUCounters, error) {
	var out contract.CPUCounters
	var idle uint64
	found := false
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		if fields[0] != "cpu" {
			out.Count++
			continue
		}
		if len(fields) < 5 {
			return contract.CPUCounters{}, errUnreadable
		}
		for i, field := range fields[1:min(len(fields), 9)] {
			value, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return contract.CPUCounters{}, errUnreadable
			}
			out.Total += value
			if i == 3 || i == 4 { // idle, iowait
				idle += value
			}
		}
		found = true
	}
	if !found {
		return contract.CPUCounters{}, errUnreadable
	}
	out.Busy = out.Total - idle
	return out, nil
}

// parseMeminfo: /proc/meminfo; used = MemTotal − MemAvailable. Without
// MemAvailable (very old kernel), only the total is known.
func parseMeminfo(text string) (contract.MemoryCounters, error) {
	values := map[string]int64{}
	for _, line := range strings.Split(text, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok || (name != "MemTotal" && name != "MemAvailable") {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		if value, err := strconv.ParseInt(fields[0], 10, 53); err == nil && value >= 0 {
			values[name] = value * 1024 // kB
		}
	}
	total := values["MemTotal"]
	if total == 0 {
		return contract.MemoryCounters{}, errUnreadable
	}
	out := contract.MemoryCounters{TotalBytes: total}
	if available, ok := values["MemAvailable"]; ok && available <= total {
		used := total - available
		out.UsedBytes = &used
	}
	return out, nil
}
