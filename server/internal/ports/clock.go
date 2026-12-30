// Package ports defines the infrastructure interfaces owned by the Odea
// application core. Adapters implement these ports without leaking external
// driver types into the domain or application layers.
package ports

import (
	"sync"
	"time"
)

// Production uses RealClock; tests inject a controllable FakeClock.
type Clock interface {
	Now() time.Time
}

// RealClock implements Clock using the system wall clock normalized to UTC.
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

// FakeClock implements Clock with a deterministic, concurrency-safe UTC instant
// for unit and integration tests.
type FakeClock struct {
	mu  sync.RWMutex
	now time.Time
}

func NewFakeClock(initial time.Time) *FakeClock {
	return &FakeClock{now: initial.UTC()}
}

func (c *FakeClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

func (c *FakeClock) Set(t time.Time) {
	c.mu.Lock()
	c.now = t.UTC()
	c.mu.Unlock()
}

func (c *FakeClock) Advance(d time.Duration) time.Time {
	c.mu.Lock()
	c.now = c.now.Add(d)
	next := c.now
	c.mu.Unlock()
	return next
}
