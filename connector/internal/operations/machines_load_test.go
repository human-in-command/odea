package operations

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestLoadLine(t *testing.T) {
	percent, high, average := 42.4, 90.0, 35.0
	count := 8
	used, total := int64(12<<30), int64(32<<30)
	averageUsed := float64(11 << 30)
	now := time.Date(2026, 3, 1, 12, 30, 30, 0, time.UTC)

	fresh := apiv3.MachineLoad{
		State: apiv3.MachineLoadFresh, Minute: "2026-03-01T12:29:00Z",
		Last: &apiv3.MachineLoadMinute{
			CPUPercent: &percent, CPUPercentMax: &high, CPUCount: &count,
			MemoryUsedBytes: &used, MemoryTotalBytes: &total,
			GPUs: []apiv3.MachineLoadGPU{{Index: 0, Name: "Card", Percent: &average}, {Index: 1, Name: "Other"}},
		},
		Mean10m: &apiv3.MachineLoadMean{CPUPercent: &average, MemoryUsedBytes: &averageUsed},
	}
	for _, c := range []struct {
		load apiv3.MachineLoad
		want string
	}{
		{fresh, "  load: cpu 42 % (max 90 %, 10 min 35 %) · 8 cpus · memory 12.0/32.0 GiB (10 min 11.0 GiB)" +
			" · gpu 0 Card, 35 % · gpu 1 Other"},
		{apiv3.MachineLoad{State: apiv3.MachineLoadFresh, Minute: fresh.Minute,
			Last: &apiv3.MachineLoadMinute{CPUCount: &count, MemoryTotalBytes: &total}},
			"  load: 8 cpus · memory 32.0 GiB total"},
		{apiv3.MachineLoad{State: apiv3.MachineLoadStale, Minute: "2026-03-01T12:18:00Z"},
			"  load: unknown (last measured 12 min ago)"},
	} {
		if got := loadLine(c.load, now); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
}
