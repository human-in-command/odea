package domain

const GoalFirmReminderFrom = 3

// Humans get no write reminder, so a human holder or creator is passed over.
func WritesAsThreadPilot(th Thread, participants []ThreadParticipant, writer ConductAuthor) bool {
	var holder int64
	if th.MandateHolder != nil {
		holder = *th.MandateHolder
	}
	for _, pilot := range []struct {
		agent   int64
		session *int64
	}{{holder, th.MandateSession}, {th.CreatedBy, th.CreatedSession}} {
		if !agentTakesPart(participants, pilot.agent, pilot.session) {
			continue
		}
		if writer.AgentID == nil || *writer.AgentID != pilot.agent {
			return false
		}
		return pilot.session == nil || (writer.SessionID != nil && *writer.SessionID == *pilot.session)
	}
	return true
}

func agentTakesPart(participants []ThreadParticipant, agentID int64, sessionID *int64) bool {
	for _, p := range participants {
		if p.AgentID != agentID || IsHumanAgentType(p.AgentType) {
			continue
		}
		if sessionID == nil || (p.SessionID != nil && *p.SessionID == *sessionID) {
			return true
		}
	}
	return false
}
