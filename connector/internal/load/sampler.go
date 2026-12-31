package load

import (
	"context"
	"math"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	// A span during which the machine slept or stalled is discarded (maxInterval).
	SampleEvery = 10 * time.Second
	maxInterval = 30 * time.Second
)

// Used by one goroutine only: a Sampler is not safe for concurrent use.
type Sampler struct {
	Reader contract.LoadReader
	Log    func(string)

	last      contract.CPUCounters
	lastAt    time.Time
	gpuMinute time.Time
	open      []*accumulator
	failing   map[string]bool
}

type accumulator struct {
	start       time.Time
	busy, total uint64
	max         float64
	cpuCount    int
	memorySum   int64
	memoryReads int64
	memoryTotal int64
	gpus        []apiv3.MachineLoadGPU
}

func (s *Sampler) Tick(ctx context.Context, now time.Time) []apiv3.MachineLoadMinute {
	now = now.Round(0).UTC() // wall clock: a sleep of the machine counts
	cpu, err := s.Reader.CPU()
	s.report("processor", err)
	if err == nil {
		s.addCPU(now, cpu)
	} else {
		s.lastAt = time.Time{}
	}
	current := now.Truncate(time.Minute)
	memory, err := s.Reader.Memory()
	s.report("memory", err)
	if err == nil {
		s.addMemory(current, memory)
	}
	if !current.Equal(s.gpuMinute) {
		s.gpuMinute = current
		s.addGPUs(ctx, current)
	}
	return s.complete(current)
}

func (s *Sampler) addCPU(now time.Time, cpu contract.CPUCounters) {
	last, lastAt := s.last, s.lastAt
	s.last, s.lastAt = cpu, now
	if cpu.Count > 0 {
		s.minute(now.Truncate(time.Minute)).cpuCount = cpu.Count
	}
	span := now.Sub(lastAt)
	if lastAt.IsZero() || span <= 0 || span > maxInterval || cpu.Total <= last.Total || cpu.Busy < last.Busy {
		return
	}
	total, busy := cpu.Total-last.Total, cpu.Busy-last.Busy
	if busy > total {
		return
	}
	a := s.minute(lastAt.Add(span / 2).Truncate(time.Minute))
	a.busy += busy
	a.total += total
	a.max = math.Max(a.max, percent(busy, total))
	if cpu.Count > 0 {
		a.cpuCount = cpu.Count
	}
}

func (s *Sampler) addMemory(current time.Time, memory contract.MemoryCounters) {
	a := s.minute(current)
	a.memoryTotal = memory.TotalBytes
	if memory.UsedBytes != nil {
		a.memorySum += *memory.UsedBytes
		a.memoryReads++
	}
}

func (s *Sampler) addGPUs(ctx context.Context, current time.Time) {
	gpus, err := s.Reader.GPUs(ctx)
	s.report("graphics cards", err)
	if len(gpus) == 0 {
		return
	}
	a := s.minute(current)
	for _, g := range gpus {
		g.MemoryUsedBytes, g.MemoryTotalBytes = plausible(g.MemoryUsedBytes, g.MemoryTotalBytes)
		a.gpus = append(a.gpus, apiv3.MachineLoadGPU(g))
	}
}

func (s *Sampler) minute(start time.Time) *accumulator {
	for _, a := range s.open {
		if a.start.Equal(start) {
			return a
		}
	}
	a := &accumulator{start: start}
	s.open = append(s.open, a)
	return a
}

func (s *Sampler) complete(current time.Time) []apiv3.MachineLoadMinute {
	var out []apiv3.MachineLoadMinute
	kept := s.open[:0]
	for _, a := range s.open {
		if a.start.Before(current) {
			out = append(out, a.value())
		} else {
			kept = append(kept, a)
		}
	}
	s.open = kept
	return out
}

func (a *accumulator) value() apiv3.MachineLoadMinute {
	m := apiv3.MachineLoadMinute{Minute: a.start.Format(time.RFC3339), GPUs: a.gpus}
	if a.total > 0 {
		mean, high := percent(a.busy, a.total), a.max
		m.CPUPercent, m.CPUPercentMax = &mean, &high
	}
	if a.cpuCount > 0 {
		m.CPUCount = &a.cpuCount
	}
	total := a.memoryTotal
	var used *int64
	if a.memoryReads > 0 {
		mean := a.memorySum / a.memoryReads
		used = &mean
	}
	m.MemoryUsedBytes, m.MemoryTotalBytes = plausible(used, &total)
	return m
}

// The server refuses a whole batch for one implausible value: a total of zero or less, or a used memory above the total.
// A memory that shrank during the minute leaves a mean above its last total.
func plausible(used, total *int64) (*int64, *int64) {
	if used != nil && total != nil && *used > *total {
		used = nil
	}
	if total != nil && *total <= 0 {
		total = nil
	}
	return used, total
}

func percent(part, total uint64) float64 {
	return math.Round(float64(part)/float64(total)*1000) / 10
}

func (s *Sampler) report(source string, err error) {
	if err == nil {
		delete(s.failing, source)
		return
	}
	if s.failing[source] {
		return
	}
	if s.failing == nil {
		s.failing = map[string]bool{}
	}
	s.failing[source] = true
	s.Log("load: " + source + " unreadable: " + err.Error())
}
