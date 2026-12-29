package connector

import (
	"sync/atomic"
	"time"
)

// loopWatchdog emits WATCHDOG=1 while Loop keeps beating within maxStall.
type loopWatchdog struct {
	interval time.Duration
	maxStall time.Duration
	notify   func(string) error
	now      func() time.Time
	lastBeat atomic.Int64
}

func newLoopWatchdog(interval time.Duration, notify func(string) error, now func() time.Time) *loopWatchdog {
	if now == nil {
		now = time.Now
	}
	w := &loopWatchdog{
		interval: interval,
		maxStall: interval + interval/2,
		notify:   notify,
		now:      now,
	}
	w.beat()
	return w
}

func (w *loopWatchdog) beat() {
	if w == nil {
		return
	}
	w.lastBeat.Store(w.now().UnixNano())
}

func (w *loopWatchdog) tick() bool {
	if w == nil || w.notify == nil || w.interval <= 0 {
		return false
	}
	since := w.now().Sub(time.Unix(0, w.lastBeat.Load()))
	if since > w.maxStall {
		return false
	}
	_ = w.notify("WATCHDOG=1")
	return true
}

func (w *loopWatchdog) start(stop <-chan struct{}) {
	if w == nil || w.notify == nil || w.interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				w.tick()
			}
		}
	}()
}

func (c *Connector) notifyReady() {
	if c.Notify == nil {
		return
	}
	if err := c.Notify("READY=1"); err != nil && c.Journal != nil {
		c.Journal(fmtNotifyError(err))
	}
}

func fmtNotifyError(err error) string {
	return "sd_notify READY=1: " + err.Error()
}
