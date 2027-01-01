package ui

// Human lines of the Network view: member is false once a human left a thread (odea leave
// removes the participant row, keeps the messages), so no live line is drawn to it.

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
