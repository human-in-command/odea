package delivery

// Suspension of delivery: the update sets it to drain the turns in flight before replacing the binary and restarting the service.
// Suspended, the stream asks Odea for nothing and drops off nothing: messages wait at Odea's, and a session's cursor only advances
// by dropping off, so nothing is lost. A failed installation must lift it, or the machine stays mute until its next restart.
//
// The suspension carries a deadline: the command that sets it can disappear before lifting it, which once left a service mute for
// good. Without an explicit lift after suspensionDeadline, it lifts on its own ("suspension expirée" in the log).

import (
	"fmt"
	"sync"
	"time"
)

// suspensionDeadline: 90 s, above the wait for turns (update.MaxTurnsWait, 60 s) and below any incident: the guard only fires
// for a command that disappeared. A variable, so that the tests shorten it.
var suspensionDeadline = 90 * time.Second

// guards: one generation per suspension. Suspend → Lift → Suspend: a guard only lifts the suspension of its own generation.
// The Deliverer struct lives in served_list.go; this state stays here.
var guards = struct {
	sync.Mutex
	byDeliverer map[*Deliverer]*counter
}{byDeliverer: map[*Deliverer]*counter{}}

type counter struct {
	sync.Mutex
	generation uint64
}

func put(l *Deliverer) (*counter, uint64) {
	guards.Lock()
	c, ok := guards.byDeliverer[l]
	if !ok {
		c = &counter{}
		guards.byDeliverer[l] = c
	}
	guards.Unlock()
	c.Lock()
	defer c.Unlock()
	c.generation++
	return c, c.generation
}

func (c *counter) current(g uint64) bool {
	c.Lock()
	defer c.Unlock()
	return c.generation == g
}

// Idempotent; the reason is said in the log at the setting only.
func (l *Deliverer) Suspend(reason string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.suspended {
		return
	}
	l.suspended = true
	l.journal("delivery: suspended (" + reason + "); messages wait on Odea")
	deadline := suspensionDeadline // read here, not in the goroutine
	guard, generation := put(l)
	go l.expireStale(deadline, guard, generation)
}

// expireStale: without an explicit lift by the end of its delay, lifts the suspension and says so. Silent if it was lifted or set
// again meanwhile (a newer generation), or if the service stopped in the meantime.
func (l *Deliverer) expireStale(d time.Duration, guard *counter, generation uint64) {
	if l.Stop.Wait(d) {
		return
	}
	l.mu.Lock()
	if !l.suspended || !guard.current(generation) {
		l.mu.Unlock()
		return
	}
	l.suspended = false
	l.mu.Unlock()
	l.Wakeup.Set()
	l.journal(fmt.Sprintf("delivery: suspension expired (%s without resume); resuming", d))
}

func (l *Deliverer) Lift() {
	l.mu.Lock()
	if !l.suspended {
		l.mu.Unlock()
		return
	}
	l.suspended = false
	l.mu.Unlock()
	l.Wakeup.Set()
	l.journal("delivery: resumed")
}

func (l *Deliverer) Suspended() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.suspended
}
