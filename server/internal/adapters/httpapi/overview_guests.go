package httpapi

import (
	"context"
	"time"
)

// addGuestVolumes gives each guest of the overview (a code gateway agent) what a human
// carries: its non-system messages over the window in the thread its gateway opens
// (`messages`, `recent` since `recentCutoff`, and `threads: [{thread_id, messages}]`), so
// the Network view styles its line to the thread by activity, like any other participant's.
// A guest that has not written in the window keeps zero and no thread: a dotted member line.
func (rt *Router) addGuestVolumes(ctx context.Context, guests []uiOverviewGuest, windowStart, recentCutoff time.Time) {
	if rt.deps.UI == nil || len(guests) == 0 {
		return
	}
	agentIDs := make([]int64, 0, len(guests))
	threadIDs := make([]int64, 0, len(guests))
	for _, g := range guests {
		agentIDs = append(agentIDs, g.AgentID)
		threadIDs = append(threadIDs, g.ThreadID)
	}
	if len(agentIDs) == 0 {
		return
	}
	type key struct{ agent, thread int64 }
	type volume struct{ count, recent int }
	vols := make(map[key]volume, len(agentIDs))
	rows, err := rt.deps.UI.ListOverviewGuestVolumes(ctx, agentIDs, threadIDs, windowStart, recentCutoff)
	if err != nil {
		return
	}
	for _, row := range rows {
		vols[key{row.AgentID, row.ThreadID}] = volume{count: row.Count, recent: row.Recent}
	}
	for i := range guests {
		g := &guests[i]
		v, ok := vols[key{g.AgentID, g.ThreadID}]
		if !ok || v.count == 0 {
			continue
		}
		g.Messages = v.count
		g.Recent = v.recent
		g.Threads = []uiOverviewGuestThread{{ThreadID: g.ThreadID, Messages: v.count}}
	}
}
