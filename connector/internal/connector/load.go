// The load of the machine, sent to Odea minute by minute (PUT
// /api/v3/connector/machine-load). One goroutine reads the counters and sends
// the finished minutes; minutes measured while Odea was away wait, one hour at
// most.
package connector

import (
	"context"
	"errors"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/load"
	"odea/shared/apiv3"
)

const (
	loadRoute       = "/api/v3/connector/machine-load"
	loadSendTimeout = 10 * time.Second
	loadNoRouteWait = time.Hour
)

// loadOutbox holds the minutes Odea has not taken yet.
type loadOutbox struct {
	put     func(apiv3.MachineLoadBatchRequest) error
	log     func(string)
	pending []apiv3.MachineLoadMinute
	noRoute time.Time // Odea did not know the route then
	failing bool
}

// add keeps the minutes that carry a value, the last MachineLoadBatchMax of
// them.
func (o *loadOutbox) add(minutes []apiv3.MachineLoadMinute) {
	for _, m := range minutes {
		if m.CPUPercent != nil || m.CPUCount != nil || m.MemoryUsedBytes != nil ||
			m.MemoryTotalBytes != nil || len(m.GPUs) > 0 {
			o.pending = append(o.pending, m)
		}
	}
	if extra := len(o.pending) - apiv3.MachineLoadBatchMax; extra > 0 {
		o.pending = o.pending[extra:]
	}
}

// send: a refused batch (400) is dropped; any other failure keeps it. An Odea
// without the route is asked again an hour later.
func (o *loadOutbox) send(now time.Time) {
	if len(o.pending) == 0 || (!o.noRoute.IsZero() && now.Sub(o.noRoute) < loadNoRouteWait) {
		return
	}
	err := o.put(apiv3.MachineLoadBatchRequest{Minutes: o.pending})
	var refusal *api.Refusal
	switch {
	case err == nil:
		o.pending, o.noRoute = nil, time.Time{}
		if o.failing {
			o.log("load: sending restored")
		}
		o.failing = false
	case missingRoute(err):
		if o.noRoute.IsZero() {
			o.log("load: Odea does not yet support PUT " + loadRoute + "; retrying every " + loadNoRouteWait.String())
		}
		o.noRoute = now
	default:
		if errors.As(err, &refusal) && refusal.Code == 400 {
			o.pending = nil
		}
		if !o.failing {
			o.log("load: " + err.Error())
		}
		o.failing = true
	}
}

// LoadLoop reads the load of the machine every load.SampleEvery, on the round
// seconds, and sends each finished minute.
func (c *Connector) LoadLoop() {
	sampler := &load.Sampler{Reader: load.SystemReader(), Log: c.Journal}
	outbox := &loadOutbox{log: c.Journal, put: func(batch apiv3.MachineLoadBatchRequest) error {
		_, _, err := c.CallRaw("PUT", loadRoute, batch, loadSendTimeout, 0)
		return err
	}}
	for {
		now := time.Now()
		time.Sleep(now.Truncate(load.SampleEvery).Add(load.SampleEvery).Sub(now))
		minutes := sampler.Tick(context.Background(), time.Now())
		if len(minutes) > 0 {
			outbox.add(minutes)
			outbox.send(time.Now())
		}
	}
}
