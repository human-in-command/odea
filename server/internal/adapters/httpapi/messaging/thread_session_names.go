package messaging

import (
	"context"
)

// sessionNames gives, by reference handle#code, the current name of the
// sessions the system lines of a thread designate: its own, else that of the
// session that took it over. Only a session of an owner present in the thread,
// whose agent and machine match the reference, gets a name.
func (h *Handler) sessionNames(ctx context.Context, threadID int64, refs map[string]string) map[string]string {
	if len(refs) == 0 || h.deps.Messaging == nil {
		return nil
	}
	names, err := h.deps.Messaging.ListThreadSessionNames(ctx, threadID, refs)
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "session names of system lines", "error", err)
		}
		return nil
	}
	return names
}
