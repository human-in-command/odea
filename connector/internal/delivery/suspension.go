package delivery

// The update sets the suspension to drain the turns in flight before it replaces the binary and restarts the service.
// Suspended, nothing is asked of Odea or dropped off; a session's cursor advances only by dropping off, so nothing is lost.
// The suspension carries a deadline: a command that dies before lifting it must not leave the service mute.

import (
	"fmt"
	"sync"
	"time"
)

// 90 s: above the wait for turns (update.MaxTurnsWait, 60 s), so the guard fires only for a command that disappeared.
// A variable so the tests can shorten it.
var suspensionDeadline = 90 * time.Second

// One generation per suspension: a guard lifts only the suspension of its own generation (Suspend, Lift, Suspend).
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
