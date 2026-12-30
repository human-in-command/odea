package ui

import "context"

// The human lines of the Network view (GET /api/v3/ui/overview). The payload tells a
// human ↔ thread line twice: `threads[].humans[]` (who wrote in a thread) and
// `humans[].threads[]` (where a human wrote). Both carry `member`, as `threads[].sessions[]`
// do: whether the human agent still takes part in the thread. Leaving (`odea leave`, the
// "Leave" action) removes the `thread_participants` row and keeps the messages, so the line
// stays in the history with member=false, and the Network view draws no live line between
// the human and the thread they left.

// humanMemberRow: a human agent currently taking part in a thread.
type humanMemberRow struct {
	agentID     int64
	handle      string
	userID      int64
	displayName string
}

// humanThreadCount: the messages a human agent wrote in a thread over the window.
type humanThreadCount struct {
	threadID int64
	count    int
	recent   int
}

// threadHumanEntries builds `threads[].humans`: the humans who wrote in a thread over the
// window (`byID`, in `order` of their first message), each flagged `member`, false once
// their agent left the thread (not among its current human `members`).
func threadHumanEntries(order []int64, byID map[int64]*overviewThreadHuman, members []humanMemberRow) []overviewThreadHuman {
	out := make([]overviewThreadHuman, 0, len(order))
	for _, agentID := range order {
		entry := *byID[agentID]
		stillMember := false
		for _, hm := range members {
			if hm.agentID == agentID {
				stillMember = true
				break
			}
		}
		entry.Member = stillMember
		out = append(out, entry)
	}
	return out
}

type humanPair struct{ agent, thread int64 }

// humanThreadEntries builds `humans[].threads` for the human `agentID`: the threads where
// they wrote over the window (`counts`), each flagged `member` like `threadHumanEntries`
// does. Without `members` (unknown), the entries carry no flag: the Network view then keeps
// their lines, as with an older server.
func humanThreadEntries(agentID int64, counts []humanThreadCount, members map[humanPair]struct{}) []overviewHumanThread {
	out := make([]overviewHumanThread, 0, len(counts))
	for _, c := range counts {
		entry := overviewHumanThread{ThreadID: c.threadID, Messages: c.count}
		if members != nil {
			_, member := members[humanPair{agentID, c.threadID}]
			m := member
			entry.Member = &m
		}
		out = append(out, entry)
	}
	return out
}

// loadHumanMembers returns the current participations of the human agents `agentIDs`, as
// (agent, thread) pairs. Nil when unknown (a failed read): see `humanThreadEntries`.
func (h *Handler) loadHumanMembers(ctx context.Context, agentIDs []int64) map[humanPair]struct{} {
	if h.deps.UI == nil || len(agentIDs) == 0 {
		return nil
	}
	rows, err := h.deps.UI.ListHumanThreadParticipations(ctx, agentIDs)
	if err != nil {
		return nil
	}
	members := make(map[humanPair]struct{}, len(rows))
	for _, row := range rows {
		members[humanPair{agent: row.AgentID, thread: row.ThreadID}] = struct{}{}
	}
	return members
}

func (h *Handler) loadWriterMembers(ctx context.Context, agentIDs []int64, written map[int64][]humanThreadCount) map[humanPair]struct{} {
	if len(written) == 0 {
		return nil
	}
	return h.loadHumanMembers(ctx, agentIDs)
}
