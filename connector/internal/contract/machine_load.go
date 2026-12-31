package contract

import "context"

// A reader never sleeps and keeps no goroutine of its own: the caller injects the clock and the files.

type CPUCounters struct {
	Busy  uint64
	Total uint64
	Count int
}

type MemoryCounters struct {
	UsedBytes  *int64
	TotalBytes int64
}

// A nil field is a value that could not be read, never 0. Name is not sanitized here: the caller checks it with apiv3.ValidMachineLoadGPUName before sending.
type GPUCounter struct {
	Index            int
	Name             string
	Percent          *float64
	MemoryUsedBytes  *int64
	MemoryTotalBytes *int64
}

// An error means the value is unknown for this read. A reader never blocks the deliveries or the launches of sessions.
type LoadReader interface {
	CPU() (CPUCounters, error)
	Memory() (MemoryCounters, error)
	GPUs(ctx context.Context) ([]GPUCounter, error)
}
