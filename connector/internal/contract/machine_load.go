package contract

import "context"

// The machine load is read by a LoadReader, one implementation per system,
// behind build tags. Clock and files are injected by the caller; a reader does
// no sleep and keeps no goroutine of its own.

// CPUCounters are the cumulative processor ticks since boot, and the number of
// processors. The percent of a minute is the busy share of the ticks between
// two readings, so a single reading gives no percent.
type CPUCounters struct {
	Busy  uint64 // ticks spent busy (every state but idle and iowait)
	Total uint64 // all ticks
	Count int    // logical processors
}

// MemoryCounters are the memory of the machine at the moment of the read.
type MemoryCounters struct {
	UsedBytes  *int64 // nil when the system does not tell it
	TotalBytes int64
}

// GPUCounter is one GPU read at one moment. A nil field is a value that could
// not be read, never 0. Name is not sanitized here: the caller checks it with
// apiv3.ValidMachineLoadGPUName before sending it.
type GPUCounter struct {
	Index            int
	Name             string
	Percent          *float64
	MemoryUsedBytes  *int64
	MemoryTotalBytes *int64
}

// LoadReader reads the counters of one machine. An error means the value is
// unknown for this read: the caller leaves it absent in the minute, and logs a
// failure once, not every minute. A reader never blocks the deliveries or the
// launches of sessions.
type LoadReader interface {
	// CPU returns the cumulative processor counters.
	CPU() (CPUCounters, error)
	// Memory returns the memory in use and the memory installed.
	Memory() (MemoryCounters, error)
	// GPUs returns one entry per GPU the reader knows. It returns no entry and
	// no error when the machine has no GPU or no supported maker.
	GPUs(ctx context.Context) ([]GPUCounter, error)
}
