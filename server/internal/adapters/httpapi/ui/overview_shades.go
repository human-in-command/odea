package ui

import "context"

func (h *Handler) addOverviewShades(ctx context.Context, userID int64, payload *OverviewResponse) {
	if h.deps.ListSessionShades == nil {
		return
	}
	var codes []string
	for _, session := range payload.Window.Sessions {
		codes = append(codes, session.Code)
	}
	for _, thread := range payload.Window.Threads {
		for _, session := range thread.Sessions {
			codes = append(codes, session.Code)
		}
	}
	if len(codes) == 0 {
		return
	}
	shades, err := h.deps.ListSessionShades(ctx, userID, codes)
	if err != nil {
		h.warnTints(ctx, "overview shades unread", err)
		return
	}
	payload.Shades = shades
}
