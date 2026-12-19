package domain

import "fmt"

// Builders of the thread lines the workers write, shared by the writers and by the
// test that renders each of them next to the line it replaced (#1163).

// TurnCutWaitEvent is the line that says a session waits for a usage limit to lift.
func TurnCutWaitEvent(provider, session string) InvitedEvent {
	return InvitedEvent{
		Cause:  InviteCauseTurnCutWait,
		Credit: &CreditExhaustedDetail{Provider: provider, Session: session},
	}
}

// TurnCutResumeEvent is the line that wakes a session once its usage limit lifted.
// It has no occurrence number: it is not one of a wake-up's own.
func TurnCutResumeEvent(text string) WakeEvent {
	return WakeEvent{Cause: "turn_cut_resume", Text: text}
}

// CreditMovedLineEvent is the line that says where a session was moved.
func CreditMovedLineEvent(session, provider, tool, model, cause string) InvitedEvent {
	return InvitedEvent{
		Cause: InviteCauseCreditMoved,
		CreditMoved: &CreditMovedDetail{
			CreditReason: cause, Model: model, Provider: provider, Session: session, Tool: tool,
		},
	}
}

// AutoHandoffSuspendedEvent is the line that says automatic handoffs stop for a session.
func AutoHandoffSuspendedEvent(sessionID int64, abandoned int) LaunchFailedEvent {
	return LaunchFailedEvent{AbandonedAuto: abandoned, SessionID: sessionID}
}

// PendingInviteAcceptedEvent is the line that says a pending invitation was taken up.
func PendingInviteAcceptedEvent(invitedByKind, invitedByLabel, inviteRef string, agentID, sessionID int64, withHistory bool) InvitedEvent {
	ev := InvitedEvent{
		Actor:     NamedEventActor(invitedByKind, invitedByLabel),
		AgentID:   agentID,
		Cause:     InviteCauseRequested,
		Invitee:   inviteRef,
		Pending:   InvitePendingStateAccepted,
		SessionID: sessionID,
	}
	if !withHistory {
		ev.History = "without history"
	}
	return ev
}

// GatewaySoonEvent is the line that warns a guest access ends in a few minutes.
func GatewaySoonEvent(gatewayID int64, name, deadline string, minutes int) InvitedEvent {
	return InvitedEvent{
		Actor: EventActor{Kind: EventActorGateway, Name: name},
		Cause: InviteCauseGateway,
		Gateway: &GatewayEventDetail{
			Deadline: deadline, GatewayID: gatewayID, In: fmt.Sprintf("%d min", minutes), Step: GatewayStepSoon,
		},
		Invitee: name,
	}
}

// OrphanEndFailedEvent is the line that says ending a session by action failed.
func OrphanEndFailedEvent(action int64, reason string) EndFailedEvent {
	return EndFailedEvent{Action: action, Reason: reason}
}

// ShownAsText reports whether the screens have no sentence for this line: they
// show the server's own text, as they did when the line carried too little to be
// decoded. The lines are those the workers write without the fields the screens
// read: a session moved, a wait for a usage limit, the automatic-handoff breaker
// and an end that failed before any session was known.
func ShownAsText(ev ThreadEvent) bool {
	switch e := ev.(type) {
	case InvitedEvent:
		return e.Cause == InviteCauseCreditMoved || e.Cause == InviteCauseTurnCutWait
	case LaunchFailedEvent:
		return e.Reason == "" && e.AbandonedAuto > 0
	case EndFailedEvent:
		return e.Session == "" && e.Action > 0
	default:
		return false
	}
}
