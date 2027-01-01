package worker

import "time"

type TickMetrics interface {
	ObserveWorkerTick(loop string, d time.Duration)
}
