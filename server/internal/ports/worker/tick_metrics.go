package worker

import "time"

// TickMetrics records how long each tick of a worker loop took, by loop name.
type TickMetrics interface {
	ObserveWorkerTick(loop string, d time.Duration)
}
