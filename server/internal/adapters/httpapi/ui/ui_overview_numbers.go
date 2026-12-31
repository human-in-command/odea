package ui

func memberSessionIDs(acc *overviewThreadAcc, members []string) []int64 {
	ids := make([]int64, 0, len(members))
	for _, code := range members {
		ids = append(ids, acc.sessIDs[code])
	}
	return ids
}

func numberOverviewThreads(sessions []OverviewSession, threads []overviewThread) {
	heads := make(map[int64]int64, len(sessions))
	for _, session := range sessions {
		heads[session.SessionID] = session.SessionID
		for _, former := range session.handoffSessionIDs {
			heads[former] = session.SessionID
		}
	}
	number := func(sessionID *int64) {
		if head, ok := heads[*sessionID]; ok {
			*sessionID = head
		}
	}
	for _, thread := range threads {
		for i := range thread.Sessions {
			number(&thread.Sessions[i].SessionID)
		}
		for i := range thread.MemberSessionIDs {
			number(&thread.MemberSessionIDs[i])
		}
		for i := range thread.Last3 {
			number(&thread.Last3[i].AuthorSessionID)
		}
	}
}
