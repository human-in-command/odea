package domain

import (
	"fmt"
	"time"

	"odea/shared/apiv3"
)

// AllMachineLoadStates is the closed list of the states a machine's load can be
// in. Its values are defined once, in the shared wire contract.
func AllMachineLoadStates() []apiv3.MachineLoadState {
	return apiv3.AllMachineLoadStates()
}

// machineLoadBadRequest is the HTTP status of a refused load batch (400).
const machineLoadBadRequest = 400

// MachineLoadSample is one UTC minute of one machine's load, as it is stored.
// A nil figure was not read: it is never 0 by default.
type MachineLoadSample struct {
	Minute           time.Time
	CPUPercent       *float64
	CPUPercentMax    *float64
	CPUCount         *int
	MemoryUsedBytes  *int64
	MemoryTotalBytes *int64
	GPUs             []apiv3.MachineLoadGPU
}

// ParseMachineLoadBatch checks a batch of minutes sent by a connector against
// the server clock now and the shared bounds. The batch is all or nothing: one
// refused minute refuses the whole batch. A minute must be the start of a UTC
// minute, must not be after now plus the future skew, and must not repeat
// inside the batch.
func ParseMachineLoadBatch(now time.Time, minutes []apiv3.MachineLoadMinute) ([]MachineLoadSample, error) {
	if len(minutes) == 0 || len(minutes) > apiv3.MachineLoadBatchMax {
		return nil, machineLoadRefusal(
			fmt.Sprintf("A load batch carries from 1 to %d minutes, and this one carries %d.", apiv3.MachineLoadBatchMax, len(minutes)),
			fmt.Sprintf("Send the minutes in batches of at most %d.", apiv3.MachineLoadBatchMax),
		)
	}
	limit := now.Add(apiv3.MachineLoadFutureSkew)
	seen := make(map[int64]bool, len(minutes))
	out := make([]MachineLoadSample, 0, len(minutes))
	for i, m := range minutes {
		at, err := time.Parse(time.RFC3339, m.Minute)
		if err != nil {
			return nil, machineLoadRefusal(
				fmt.Sprintf("Minute %d is not an RFC 3339 time.", i),
				"Send each minute as the UTC start of the minute, for example 2026-12-22T20:13:00Z.",
			)
		}
		at = at.UTC()
		if !at.Equal(at.Truncate(time.Minute)) {
			return nil, machineLoadRefusal(
				fmt.Sprintf("Minute %d is not the start of a minute.", i),
				"Send each minute with zero seconds, for example 2026-12-22T20:13:00Z.",
			)
		}
		if at.After(limit) {
			return nil, machineLoadRefusal(
				fmt.Sprintf("Minute %d is later than the server clock plus %s.", i, apiv3.MachineLoadFutureSkew),
				"Measure the minute when it has passed, and check the clock of the machine.",
			)
		}
		key := at.Unix()
		if seen[key] {
			return nil, machineLoadRefusal(
				fmt.Sprintf("Minute %d is repeated in the batch.", i),
				"Send each minute once per batch.",
			)
		}
		seen[key] = true
		sample, err := machineLoadSample(i, at, m)
		if err != nil {
			return nil, err
		}
		out = append(out, sample)
	}
	return out, nil
}

// machineLoadSample checks the figures of one minute and copies them.
func machineLoadSample(i int, at time.Time, m apiv3.MachineLoadMinute) (MachineLoadSample, error) {
	if m.CPUPercent != nil && !apiv3.ValidMachineLoadPercent(*m.CPUPercent) {
		return MachineLoadSample{}, machineLoadPercentRefusal(i, "cpu_percent")
	}
	if m.CPUPercentMax != nil && !apiv3.ValidMachineLoadPercent(*m.CPUPercentMax) {
		return MachineLoadSample{}, machineLoadPercentRefusal(i, "cpu_percent_max")
	}
	if m.CPUCount != nil && *m.CPUCount <= 0 {
		return MachineLoadSample{}, machineLoadRefusal(
			fmt.Sprintf("Minute %d has a cpu_count of %d; it must be above 0.", i, *m.CPUCount),
			"Send the number of logical processors, or leave cpu_count out when it is unknown.",
		)
	}
	if err := checkMachineLoadMemory(i, "", m.MemoryUsedBytes, m.MemoryTotalBytes); err != nil {
		return MachineLoadSample{}, err
	}
	if len(m.GPUs) > apiv3.MachineLoadGPUMax {
		return MachineLoadSample{}, machineLoadRefusal(
			fmt.Sprintf("Minute %d carries %d GPUs; the most is %d.", i, len(m.GPUs), apiv3.MachineLoadGPUMax),
			fmt.Sprintf("Send at most %d GPUs per minute.", apiv3.MachineLoadGPUMax),
		)
	}
	for j, g := range m.GPUs {
		if g.Index < 0 {
			return MachineLoadSample{}, machineLoadRefusal(
				fmt.Sprintf("Minute %d, GPU %d has a negative index.", i, j),
				"Send the index the GPU has on the machine, from 0.",
			)
		}
		if !apiv3.ValidMachineLoadGPUName(g.Name) {
			return MachineLoadSample{}, machineLoadRefusal(
				fmt.Sprintf("Minute %d, GPU %d has a name that is empty, longer than %d characters, or contains a control character.", i, j, apiv3.MachineLoadGPUNameMaxLen),
				"Send the GPU name without control characters, at most 64 characters.",
			)
		}
		if g.Percent != nil && !apiv3.ValidMachineLoadPercent(*g.Percent) {
			return MachineLoadSample{}, machineLoadRefusal(
				fmt.Sprintf("Minute %d, GPU %d has a percent outside 0 to 100.", i, j),
				"Send the GPU percentage from 0 to 100, or leave it out when it cannot be read.",
			)
		}
		if err := checkMachineLoadMemory(i, fmt.Sprintf(", GPU %d", j), g.MemoryUsedBytes, g.MemoryTotalBytes); err != nil {
			return MachineLoadSample{}, err
		}
	}
	gpus := m.GPUs
	if len(gpus) == 0 {
		gpus = nil
	}
	return MachineLoadSample{
		Minute:           at,
		CPUPercent:       m.CPUPercent,
		CPUPercentMax:    m.CPUPercentMax,
		CPUCount:         m.CPUCount,
		MemoryUsedBytes:  m.MemoryUsedBytes,
		MemoryTotalBytes: m.MemoryTotalBytes,
		GPUs:             gpus,
	}, nil
}

// checkMachineLoadMemory refuses a total that is not above 0, a negative use,
// and a use above its total. An absent figure is not checked against the other.
func checkMachineLoadMemory(i int, where string, used, total *int64) error {
	if total != nil && *total <= 0 {
		return machineLoadRefusal(
			fmt.Sprintf("Minute %d%s has a memory total of %d bytes; it must be above 0.", i, where, *total),
			"Send the memory total in bytes, or leave it out when it cannot be read.",
		)
	}
	if used != nil && *used < 0 {
		return machineLoadRefusal(
			fmt.Sprintf("Minute %d%s has a negative memory use.", i, where),
			"Send the memory in use in bytes, from 0.",
		)
	}
	if used != nil && total != nil && *used > *total {
		return machineLoadRefusal(
			fmt.Sprintf("Minute %d%s uses more memory than its total.", i, where),
			"Check that the used and total figures come from the same reading.",
		)
	}
	return nil
}

func machineLoadPercentRefusal(i int, field string) error {
	return machineLoadRefusal(
		fmt.Sprintf("Minute %d has a %s outside 0 to 100.", i, field),
		"Send percentages from 0 to 100, or leave the figure out when it cannot be read.",
	)
}

func machineLoadRefusal(why, whatToDo string) error {
	return NewRefusal(machineLoadBadRequest, apiv3.CodeInvalidFields, why, whatToDo)
}

// BuildMachineLoad is the load a machine shows, from its stored minutes. It is
// nil when the machine never reported one. A last minute older than the stale
// limit is stale and carries no figures. Otherwise it carries the last minute
// and the mean of the window, taken only over the minutes that carry each value.
func BuildMachineLoad(now time.Time, samples []MachineLoadSample) *apiv3.MachineLoad {
	if len(samples) == 0 {
		return nil
	}
	last := samples[0]
	for _, s := range samples[1:] {
		if s.Minute.After(last.Minute) {
			last = s
		}
	}
	out := &apiv3.MachineLoad{Minute: last.Minute.UTC().Format(time.RFC3339)}
	// The limit counts from the end of the minute, not from its start: a minute
	// is complete once it has passed.
	if now.Sub(last.Minute.Add(time.Minute)) > apiv3.MachineLoadStaleAfter {
		out.State = apiv3.MachineLoadStale
		return out
	}
	out.State = apiv3.MachineLoadFresh
	wire := machineLoadWire(last)
	out.Last = &wire
	out.Mean10m = machineLoadMean(now.Add(-apiv3.MachineLoadWindow), samples)
	return out
}

func machineLoadWire(s MachineLoadSample) apiv3.MachineLoadMinute {
	var count *int
	if s.CPUCount != nil {
		c := *s.CPUCount
		count = &c
	}
	return apiv3.MachineLoadMinute{
		Minute:           s.Minute.UTC().Format(time.RFC3339),
		CPUPercent:       s.CPUPercent,
		CPUPercentMax:    s.CPUPercentMax,
		CPUCount:         count,
		MemoryUsedBytes:  s.MemoryUsedBytes,
		MemoryTotalBytes: s.MemoryTotalBytes,
		GPUs:             s.GPUs,
	}
}

// machineLoadMean averages the minutes at or after from that carry each value.
// It is nil when no minute of the window carries either value.
func machineLoadMean(from time.Time, samples []MachineLoadSample) *apiv3.MachineLoadMean {
	var cpuSum, memSum float64
	var cpuN, memN int
	for _, s := range samples {
		if s.Minute.Before(from) {
			continue
		}
		if s.CPUPercent != nil {
			cpuSum += *s.CPUPercent
			cpuN++
		}
		if s.MemoryUsedBytes != nil {
			memSum += float64(*s.MemoryUsedBytes)
			memN++
		}
	}
	if cpuN == 0 && memN == 0 {
		return nil
	}
	mean := &apiv3.MachineLoadMean{}
	if cpuN > 0 {
		v := cpuSum / float64(cpuN)
		mean.CPUPercent = &v
	}
	if memN > 0 {
		v := memSum / float64(memN)
		mean.MemoryUsedBytes = &v
	}
	return mean
}
