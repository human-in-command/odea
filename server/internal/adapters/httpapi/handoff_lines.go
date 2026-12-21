package httpapi

import (
	"context"
	"encoding/json"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// shareHandoffLines leaves the whole handoff line to the owner of the handoff;
// every other reader only learns which session took over from which. It covers
// the lines already written.
func (rt *Router) shareHandoffLines(ctx context.Context, viewerUserID int64, items []messageItemResponse) {
	type line struct {
		item *messageItemResponse
		data map[string]any
	}
	var lines []line
	var ids []int64
	for i := range items {
		if items[i].Kind != domain.MessageKindSystem {
			continue
		}
		var data map[string]any
		if json.Unmarshal(items[i].EventData, &data) != nil || !domain.IsHandoffLine(data) {
			continue
		}
		lines = append(lines, line{&items[i], data})
		if id := domain.HandoffLineID(data); id > 0 {
			ids = append(ids, id)
		}
	}
	if len(lines) == 0 {
		return
	}
	own := make(map[int64]bool, len(ids))
	if rt.deps.UI != nil && viewerUserID > 0 && len(ids) > 0 {
		if got, err := rt.deps.UI.ListOwnedHandoffIDs(ctx, viewerUserID, ids); err == nil {
			own = got
		}
	}
	for _, l := range lines {
		if !own[domain.HandoffLineID(l.data)] {
			content, shared := domain.SharedHandoffLine(l.data)
			l.item.Content = content
			b, err := json.Marshal(shared)
			if err != nil {
				continue
			}
			l.item.EventData = httpx.ServedEventData(httpx.CanonicalRawJSON(b))
		}
	}
}
