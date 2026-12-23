package apiv3

import (
	"time"
	"unicode"
	"unicode/utf8"
)

// Machine load: how busy a machine is, one UTC minute at a time. The machine
// that measures a minute owns it; the server only stores it. A value that
// could not be read is absent (nil, then omitted), never 0.

// Bounds of the machine load, enforced by the server and by the connector.
const (
	// MachineLoadBatchMax is the most minutes in one PUT, and the most the
	// connector keeps waiting for a server that is away.
	MachineLoadBatchMax = 60
	// MachineLoadGPUMax is the most GPUs one minute can carry.
	MachineLoadGPUMax = 32
	// MachineLoadGPUNameMaxLen is the longest GPU name, in characters.
	MachineLoadGPUNameMaxLen = 64
	// MachineLoadFutureSkew is how far ahead of the server clock a minute may be.
	MachineLoadFutureSkew = 2 * time.Minute
	// MachineLoadStaleAfter is the age beyond which a load is stale and shown without figures.
	MachineLoadStaleAfter = 5 * time.Minute
	// MachineLoadWindow is the span of the mean shown next to the last minute.
	MachineLoadWindow = 10 * time.Minute
	// MachineLoadRetention is how long minutes are kept before the sweeper purges them.
	MachineLoadRetention = 30 * 24 * time.Hour
)

// MachineLoadState says whether a machine's load is recent enough to show.
type MachineLoadState string

// Machine load states.
const (
	MachineLoadFresh MachineLoadState = "fresh"
	MachineLoadStale MachineLoadState = "stale"
)

// AllMachineLoadStates returns every machine load state.
func AllMachineLoadStates() []MachineLoadState {
	return []MachineLoadState{MachineLoadFresh, MachineLoadStale}
}

// Valid reports whether s is one of the closed list.
func (s MachineLoadState) Valid() bool {
	return s == MachineLoadFresh || s == MachineLoadStale
}

// MachineLoadGPU is the load of one GPU during one minute. Name is required;
// a value that cannot be read is absent.
type MachineLoadGPU struct {
	Index            int      `json:"index" api:"required,min=0"`
	Name             string   `json:"name" api:"required,min=1,max=64"`
	Percent          *float64 `json:"percent,omitempty" api:"nonnull,min=0,max=100"`
	MemoryUsedBytes  *int64   `json:"memory_used_bytes,omitempty" api:"nonnull,min=0"`
	MemoryTotalBytes *int64   `json:"memory_total_bytes,omitempty" api:"nonnull,min=1"`
}

// MachineLoadMinute is the load of one machine during one UTC minute. Minute is
// the minute's start in RFC 3339, UTC. Every value is absent when it could not
// be read; a minute with no value at all is not sent.
type MachineLoadMinute struct {
	// Start of a UTC minute, RFC 3339; at most two minutes ahead of the server clock.
	Minute           string           `json:"minute" api:"required,format=date-time"`
	CPUPercent       *float64         `json:"cpu_percent,omitempty" api:"nonnull,min=0,max=100"`
	CPUPercentMax    *float64         `json:"cpu_percent_max,omitempty" api:"nonnull,min=0,max=100"`
	CPUCount         *int             `json:"cpu_count,omitempty" api:"nonnull,min=1"`
	MemoryUsedBytes  *int64           `json:"memory_used_bytes,omitempty" api:"nonnull,min=0"`
	MemoryTotalBytes *int64           `json:"memory_total_bytes,omitempty" api:"nonnull,min=1"`
	GPUs             []MachineLoadGPU `json:"gpus,omitempty" api:"max=32"`
}

// MachineLoadBatchRequest is the body of PUT /api/v3/connector/machine-load.
type MachineLoadBatchRequest struct {
	_       struct{}            `api:"inline"`
	Minutes []MachineLoadMinute `json:"minutes" api:"required,min=1,max=60"`
}

// MachineLoadBatchResponse is returned by PUT /api/v3/connector/machine-load.
// Accepted counts the minutes stored; a minute already stored is not counted.
type MachineLoadBatchResponse struct {
	Accepted int `json:"accepted"`
}

// MachineLoadMean is the mean over the last MachineLoadWindow, taken only over
// the minutes that carry the value.
type MachineLoadMean struct {
	CPUPercent      *float64 `json:"cpu_percent,omitempty"`
	MemoryUsedBytes *float64 `json:"memory_used_bytes,omitempty"`
}

// MachineLoad is the load of a machine in GET /api/v3/machines. It is absent
// when the machine never reported one. When the state is stale, Last and
// Mean10m are absent too.
type MachineLoad struct {
	State   MachineLoadState   `json:"state"`
	Minute  string             `json:"minute"`
	Last    *MachineLoadMinute `json:"last,omitempty"`
	Mean10m *MachineLoadMean   `json:"mean_10m,omitempty"`
}

// ValidMachineLoadGPUName reports whether name fits the wire rule shared by the
// connector and the server: 1 to MachineLoadGPUNameMaxLen characters, valid
// UTF-8, and no control character.
func ValidMachineLoadGPUName(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	n := utf8.RuneCountInString(name)
	if n == 0 || n > MachineLoadGPUNameMaxLen {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ValidMachineLoadPercent reports whether p is a percentage from 0 to 100. NaN
// is refused.
func ValidMachineLoadPercent(p float64) bool {
	return p >= 0 && p <= 100
}
