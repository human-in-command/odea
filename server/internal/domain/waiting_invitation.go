package domain

import "fmt"

type WaitingInvitation struct {
	ID             int64
	ThreadID       int64
	InvitedBy      int64
	InviterSession int64
	Given          []GivenAgreement
}

func (invitation WaitingInvitation) AskEntry(agentID, sessionID int64) AskedGesture {
	return AskedGesture{
		Kind: StructureGestureEnterThread, Thread: invitation.ThreadID, Given: invitation.Given,
		By:      RecordedActor{Agent: invitation.InvitedBy, Session: invitation.InviterSession},
		Targets: []RecordedActor{{Agent: agentID, Session: sessionID}},
	}
}

func (invitation WaitingInvitation) HeldLine(arrived string, stopped *StoppedGesture) string {
	line := fmt.Sprintf("%s arrived and did not enter thread %d, where you invited its agent: ", arrived, invitation.ThreadID)
	if stopped.Needed == nil {
		return TruncateRunes(line+stopped.Refusal.Why+" The invitation still waits for another session of this agent.", agreementLineMax)
	}
	return TruncateRunes(line+stopped.Needed.Why+" The invitation still waits for another session of this agent. To bring this one in, invite it by its own address: that asks for an agreement.", agreementLineMax)
}
