// An update restarts the connector with syscall.Exec, so the children that outlive the old image stay zombies: no goroutine waits for them any more.
// Collect runs at startup, before anything is spawned; Reap waits for those pids one by one (wait4 with WNOHANG): never wait(-1), which would steal the children of exec.Cmd.Wait.
package reaper

import (
	"fmt"
	"sync"
	"time"
)

var Period = 30 * time.Second

type Heirs struct {
	mu   sync.Mutex
	pids map[int]bool
	wait func(pid int) bool
}

// Must be called at startup, before spawning anything.
func Collect() *Heirs {
	h := &Heirs{pids: map[int]bool{}, wait: waitNonBlocking}
	for _, pid := range children() {
		h.pids[pid] = true
	}
	return h
}

func (h *Heirs) Remaining() []int {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]int, 0, len(h.pids))
	for p := range h.pids {
		out = append(out, p)
	}
	return out
}

func (h *Heirs) Turn() int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for pid := range h.pids {
		if h.wait(pid) {
			delete(h.pids, pid)
			n++
		}
	}
	return n
}

func (h *Heirs) Reap(journal func(string)) {
	if len(h.Remaining()) == 0 {
		return
	}
	journal(fmt.Sprintf("reaper: %d child(ren) inherited from previous binary, will be reaped on exit %v",
		len(h.Remaining()), h.Remaining()))
	go func() {
		for {
			if n := h.Turn(); n > 0 {
				journal(fmt.Sprintf("reaper: %d inherited child(ren) reaped, %d remaining", n, len(h.Remaining())))
			}
			if len(h.Remaining()) == 0 {
				return
			}
			time.Sleep(Period)
		}
	}()
}
