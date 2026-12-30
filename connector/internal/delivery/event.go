package delivery

import (
	"sync"
	"time"
)

type Event struct {
	mu     sync.Mutex
	placed bool
	ch     chan struct{}
}

func NewEvent() *Event { return &Event{ch: make(chan struct{})} }

func (e *Event) Set() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.placed {
		e.placed = true
		close(e.ch)
	}
}

func (e *Event) Clear() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.placed {
		e.placed = false
		e.ch = make(chan struct{})
	}
}

func (e *Event) Is() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.placed
}

func (e *Event) channel() (<-chan struct{}, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ch, e.placed
}

func (e *Event) Wait(d time.Duration) bool {
	e.mu.Lock()
	if e.placed {
		e.mu.Unlock()
		return true
	}
	ch := e.ch
	e.mu.Unlock()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ch:
		return true
	case <-t.C:
		return e.Is()
	}
}
