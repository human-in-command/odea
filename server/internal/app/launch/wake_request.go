package launch

import (
	"errors"
	"slices"

	"odea/server/internal/domain"
)

// WakeRequest wakes a thread's hibernated handoffs: all when Always, else those a message
// addresses. HandoffID narrows a retry (0: whole thread). Lineage, when set, limits to
// that session and its relay successors: an automatic answer wakes that line only.
type WakeRequest struct {
	ThreadID  int64
	HandoffID int64
	Lineage   int64
	Exclude   *int64
	Always    bool
	Messages  []WokenMessage
}

// merge keeps what both requests ask for. Two requests of different lineages
// merge into a thread-wide one: a retry of one handoff is narrowed by its id.
func (w WakeRequest) merge(next WakeRequest) WakeRequest {
	out := next
	out.Always = w.Always || next.Always
	out.Messages = append(slices.Clone(w.Messages), next.Messages...)
	if extra := len(out.Messages) - domain.DeferredRetryMessages; extra > 0 {
		out.Messages = out.Messages[extra:]
	}
	if w.Exclude == nil || next.Exclude == nil || *w.Exclude != *next.Exclude {
		out.Exclude = nil
	}
	if w.Lineage != next.Lineage {
		out.Lineage = 0
	}
	return out
}

// RetriableWake reports whether a wake-up failed on a read or a write. A
// refusal, or nothing to launch on, is an answer and is not retried.
func RetriableWake(err error) bool {
	return errors.Is(domain.ReadFailed(err), domain.ErrUnavailable)
}
