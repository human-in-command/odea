package testhttp

import (
	"context"
	"sync"

	"odea/server/internal/ports"
)

// SealingTestEventBus is a thread-safe in-memory EventBus for real-time SSE sealing assertions.
type SealingTestEventBus struct {
	mu   sync.Mutex
	subs map[string]map[*SealingTestSub]struct{}
}

func (b *SealingTestEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	ev.Channel = channel
	b.mu.Lock()
	targets := make([]*SealingTestSub, 0, len(b.subs[channel]))
	for sub := range b.subs[channel] {
		targets = append(targets, sub)
	}
	b.mu.Unlock()
	for _, sub := range targets {
		select {
		case sub.ch <- ev:
		default:
		}
	}
	return nil
}

func (b *SealingTestEventBus) Subscribe(_ context.Context, channels ...string) (ports.Subscription, error) {
	sub := &SealingTestSub{
		bus:      b,
		channels: append([]string(nil), channels...),
		ch:       make(chan ports.Event, 64),
	}
	b.mu.Lock()
	for _, ch := range channels {
		if b.subs[ch] == nil {
			b.subs[ch] = make(map[*SealingTestSub]struct{})
		}
		b.subs[ch][sub] = struct{}{}
	}
	b.mu.Unlock()
	return sub, nil
}

type SealingTestSub struct {
	bus      *SealingTestEventBus
	channels []string
	ch       chan ports.Event
	once     sync.Once
}

func (s *SealingTestSub) Events() <-chan ports.Event { return s.ch }

func (s *SealingTestSub) Close() error {
	s.once.Do(func() {
		s.bus.mu.Lock()
		for _, ch := range s.channels {
			delete(s.bus.subs[ch], s)
		}
		s.bus.mu.Unlock()
		close(s.ch)
	})
	return nil
}

type O2SpyEventBus struct {
	mu     sync.Mutex
	events []ports.Event
}

func (b *O2SpyEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	ev.Channel = channel
	b.events = append(b.events, ev)
	return nil
}

func (b *O2SpyEventBus) Subscribe(_ context.Context, _ ...string) (ports.Subscription, error) {
	return nil, nil
}

func (b *O2SpyEventBus) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = nil
}

func (b *O2SpyEventBus) HasChannelEvent(channel, evType string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ev := range b.events {
		if ev.Channel == channel && ev.Type == evType {
			return true
		}
	}
	return false
}

func NewSealingTestEventBus() *SealingTestEventBus {
	return &SealingTestEventBus{
		subs: make(map[string]map[*SealingTestSub]struct{}),
	}
}
