// Lives outside contract, which holds only types and interfaces: the registry owns a mutex and mutable state.
package deliveries

import (
	"sync"

	"odea/connector/internal/contract"
)

type Deliveries struct {
	mu sync.Mutex
	m  map[string]contract.Delivery
}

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

func (l *Deliveries) ByKey(key string) contract.Delivery {
	if key == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m[key]
}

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
