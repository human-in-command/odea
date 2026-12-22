// The load line of `odea machines`.
package operations

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const gibibyte = 1 << 30

// loadLine: what a machine goes through, from the `load` of GET
// /api/v3/machines. Each value the machine could not read is left out, and a
// stale load shows no figure.
func loadLine(load apiv3.MachineLoad, now time.Time) string {
	if load.State != apiv3.MachineLoadFresh || load.Last == nil {
		at, err := time.Parse(time.RFC3339, load.Minute)
		if err != nil {
			return "  load: unknown"
		}
		return fmt.Sprintf("  load: unknown (last measured %d min ago)", int(max(now.Sub(at), 0)/time.Minute))
	}
	last := load.Last
	var mean apiv3.MachineLoadMean
	if load.Mean10m != nil {
		mean = *load.Mean10m
	}
	var parts []string
	if last.CPUPercent != nil {
		var details []string
		if last.CPUPercentMax != nil {
			details = append(details, fmt.Sprintf("max %.0f %%", *last.CPUPercentMax))
		}
		if mean.CPUPercent != nil {
			details = append(details, fmt.Sprintf("10 min %.0f %%", *mean.CPUPercent))
		}
		parts = append(parts, fmt.Sprintf("cpu %.0f %%", *last.CPUPercent)+bracketed(details))
	}
	if last.CPUCount != nil {
		parts = append(parts, fmt.Sprintf("%d cpus", *last.CPUCount))
	}
	if m := memoryText(last.MemoryUsedBytes, last.MemoryTotalBytes); m != "" {
		var details []string
		if mean.MemoryUsedBytes != nil {
			details = append(details, fmt.Sprintf("10 min %.1f GiB", *mean.MemoryUsedBytes/gibibyte))
		}
		parts = append(parts, "memory "+m+bracketed(details))
	}
	for _, g := range last.GPUs {
		values := []string{fmt.Sprintf("gpu %d %s", g.Index, g.Name)}
		if g.Percent != nil {
			values = append(values, fmt.Sprintf("%.0f %%", *g.Percent))
		}
		if m := memoryText(g.MemoryUsedBytes, g.MemoryTotalBytes); m != "" {
			values = append(values, "memory "+m)
		}
		parts = append(parts, strings.Join(values, ", "))
	}
	if len(parts) == 0 {
		return "  load: unknown"
	}
	return "  load: " + strings.Join(parts, " · ")
}

func bracketed(details []string) string {
	if len(details) == 0 {
		return ""
	}
	return " (" + strings.Join(details, ", ") + ")"
}

// memoryText: "used/total GiB", or the one that is known.
func memoryText(used, total *int64) string {
	gib := func(v *int64) string { return fmt.Sprintf("%.1f", float64(*v)/gibibyte) }
	switch {
	case used != nil && total != nil:
		return gib(used) + "/" + gib(total) + " GiB"
	case used != nil:
		return gib(used) + " GiB used"
	case total != nil:
		return gib(total) + " GiB total"
	}
	return ""
}
