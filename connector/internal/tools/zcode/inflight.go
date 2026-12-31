// The turns in flight, which a connector update waits for before restarting it.
// Only those that WOULD DIE with it.
package zcode

import (
	"sort"
)

// A turn is in flight while a sender waits for its end in the engine. Not counted: a turn of a DETACHED engine (it survives
// the restart and is re-adopted), nor a turn of an ENDED conversation (the engine says nothing about a session closed
// mid-flight, and a silent wait counted it in flight forever).
func (z *ZCode) TurnsInFlight() []string {
	finishedList := map[string]bool{}
	z.lmu.Lock()
	for _, r := range z.launchedList {
		if r.Terminated && r.Key != "" {
			finishedList[r.Key] = true
		}
	}
	z.lmu.Unlock()
	var out []string
	z.holding.mu.Lock()
	engines := make([]*heldEngine, 0, len(z.holding.byFolder))
	for _, mt := range z.holding.byFolder {
		engines = append(engines, mt)
	}
	z.holding.mu.Unlock()
	for _, mt := range engines {
		if mt.detached {
			continue // it survives the restart: the resume will re-adopt it
		}
		mt.mu.Lock()
		for session := range mt.ends {
			if finishedList[session] {
				continue
			}
			out = append(out, "conversation tenue "+session)
		}
		mt.mu.Unlock()
	}
	sort.Strings(out)
	return out
}
