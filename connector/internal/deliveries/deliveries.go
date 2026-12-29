// Package deliveries tracks an adapter's open deliveries by session key.
// The registry owns mutable state and a mutex, so it lives outside the
// contract package, which defines only types and interfaces.
package deliveries

import (
	"sync"

	"odea/connector/internal/contract"
)

// Deliveries maps session keys to open deliveries. The zero value is ready to use.
type Deliveries struct {
	mu sync.Mutex
	m  map[string]contract.Delivery
}

// Keep: the open delivery for this key.
func (l *Deliveries) Keep(key string, liv contract.Delivery) contract.Delivery {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]contract.Delivery{}
	}
	l.m[key] = liv
	return liv
}

// Forget: only if it is still that one.
func (l *Deliveries) Forget(key string, liv contract.Delivery) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m[key] == liv {
		delete(l.m, key)
	}
}

// ByKey: the open delivery for this key, or nil (to know which Odea
// session it serves).
func (l *Deliveries) ByKey(key string) contract.Delivery {
	if key == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m[key]
}

// De returns the open delivery for the session key, or nil if none exists
// or the session IDs are both known and differ.
func (l *Deliveries) De(s *contract.LocalSession) contract.Delivery {
	if s == nil || s.Key == "" {
		return nil
	}
	l.mu.Lock()
	liv := l.m[s.Key]
	l.mu.Unlock()
	if liv == nil {
		return nil
	}
	if s.WithSessionID && liv.SessionID() != 0 && liv.SessionID() != s.SessionID {
		return nil
	}
	return liv
}
