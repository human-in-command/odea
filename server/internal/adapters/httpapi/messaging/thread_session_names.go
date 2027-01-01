package messaging

import (
	"context"
)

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
