package domain

type SessionThreadPresence struct {
	SessionID       int64
	AgentID         int64
	LineageID       int64
	Active          bool
	DirectSuccessor bool
}

func FindActiveHandoffSuccessorInThread(
	sessionID int64,
	lineageID int64,
	handedOver bool,
	remaining []SessionThreadPresence,
) (SessionThreadPresence, bool) {
	if !handedOver || sessionID <= 0 {
		return SessionThreadPresence{}, false
	}
	var chosen SessionThreadPresence
	var found bool
	for _, participant := range remaining {
		if participant.SessionID <= 0 || participant.SessionID == sessionID || !participant.Active {
			continue
		}
		sameLineageRelay := lineageID > 0 && participant.LineageID == lineageID && participant.SessionID > sessionID
		if !participant.DirectSuccessor && !sameLineageRelay {
			continue
		}
		if !found || participant.SessionID > chosen.SessionID {
			chosen = participant
			found = true
		}
	}
	return chosen, found
}

func CollectHandoffSuccessorChain(
	sessionID int64,
	next func(sessionID int64) (SessionDetail, bool, error),
) ([]SessionDetail, error) {
	if sessionID <= 0 || next == nil {
		return nil, nil
	}
	currID := sessionID
	visited := map[int64]struct{}{sessionID: {}}
	var chain []SessionDetail
	for hop := 0; hop < MaxHandoffSuccessorHops; hop++ {
		succ, found, err := next(currID)
		if err != nil {
			return nil, err
		}
		if !found || succ.ID <= 0 {
			break
		}
		if _, seen := visited[succ.ID]; seen {
			break
		}
		visited[succ.ID] = struct{}{}
		chain = append(chain, succ)
		currID = succ.ID
	}
	return chain, nil
}

func FindSupersededThreadParticipant(
	sessionID int64,
	successorChain []SessionDetail,
	participants []ThreadParticipant,
) (ThreadParticipant, bool) {
	if sessionID <= 0 || len(successorChain) == 0 || len(participants) == 0 {
		return ThreadParticipant{}, false
	}
	liveSuccessors := make(map[int64]struct{}, len(successorChain))
	for _, succ := range successorChain {
		if succ.ID > 0 && succ.ID != sessionID && (succ.EndedAt == nil || succ.Hibernated) {
			liveSuccessors[succ.ID] = struct{}{}
		}
	}
	if len(liveSuccessors) == 0 {
		return ThreadParticipant{}, false
	}
	var chosen ThreadParticipant
	var found bool
	for _, participant := range participants {
		if participant.SessionID == nil {
			continue
		}
		partSessionID := *participant.SessionID
		if _, ok := liveSuccessors[partSessionID]; !ok {
			continue
		}
		if !found || partSessionID > *chosen.SessionID {
			chosen = participant
			found = true
		}
	}
	return chosen, found
}
