package domain

type SessionDepartureOutcome struct {
	Action                     SessionDepartureAction
	SuccessorSessionID         int64
	SuccessorAgentID           int64
	TransferCreatorToSuccessor bool
	TransferMandateToSuccessor bool
	CoversCreator              bool
	CoversMandate              bool
}

func DecideEndedSessionThreadDeparture(input EndedSessionThreadContext) SessionDepartureOutcome {
	if len(input.Remaining) == 0 {
		return SessionDepartureOutcome{Action: SessionDepartureSkip}
	}
	coversCreator := (input.CreatedSession != nil && *input.CreatedSession == input.SessionID) ||
		(input.CreatedSession == nil && input.CreatedBy == input.AgentID)
	coversMandate := input.MandateSession != nil && *input.MandateSession == input.SessionID
	if succ, ok := FindActiveHandoffSuccessorInThread(input.SessionID, input.LineageID, input.HandedOver, input.Remaining); ok {
		return SessionDepartureOutcome{
			Action:                     SessionDepartureSilentSuperseded,
			SuccessorSessionID:         succ.SessionID,
			SuccessorAgentID:           succ.AgentID,
			TransferCreatorToSuccessor: coversCreator,
			TransferMandateToSuccessor: coversMandate,
		}
	}
	return SessionDepartureOutcome{
		Action:        SessionDepartureAnnounce,
		CoversCreator: coversCreator,
		CoversMandate: coversMandate,
	}
}
