package connector

import "sync"

type toolHolds struct {
	mu    sync.Mutex
	users map[string]int
	held  map[string]chan struct{}
}

func (h *toolHolds) tryUse(tool string) (func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held[tool] != nil {
		return nil, false
	}
	if h.users == nil {
		h.users = map[string]int{}
	}
	h.users[tool]++
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.users[tool]--
	}, true
}

func (h *toolHolds) use(tool string) func() {
	for {
		if release, ok := h.tryUse(tool); ok {
			return release
		}
		if lifted := h.lifted(tool); lifted != nil {
			<-lifted
		}
	}
}

func (h *toolHolds) lifted(tool string) <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.held[tool]
}

func (h *toolHolds) hold(tool string) (func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held[tool] != nil || h.users[tool] > 0 {
		return nil, false
	}
	if h.held == nil {
		h.held = map[string]chan struct{}{}
	}
	lifted := make(chan struct{})
	h.held[tool] = lifted
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.held, tool)
		close(lifted)
	}, true
}

func (c *Connector) UseTool(tool string) (func(), bool) { return c.holds.tryUse(tool) }
