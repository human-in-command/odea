package domain

import "fmt"

// Builders of the thread lines the workers write, shared by the writers and by the
// test that renders each of them next to the line it replaced (#1163).

func TurnCutWaitEvent(provider, session string) InvitedEvent {
	return InvitedEvent{
		Cause:  InviteCauseTurnCutWait,
		Credit: &CreditExhaustedDetail{Provider: provider, Session: session},
	}
}

// TurnCutResumeEvent is the line that wakes a session once its usage limit lifted.
// It has no occurrence number: it is not one of a wake-up's own.
func TurnCutResumeEvent(text string) WakeEvent {
	return WakeEvent{Cause: "turn_cut_resume", Text: text, What: WakeWhatOccurrence}
}

func CreditMovedLineEvent(session, provider, tool, model, cause string) InvitedEvent {
	return InvitedEvent{
		Cause: InviteCauseCreditMoved,
		CreditMoved: &CreditMovedDetail{
			CreditReason: cause, Model: model, Provider: provider, Session: session, Tool: tool,
		},
	}
}

func AutoHandoffSuspendedEvent(sessionID int64, abandoned int) LaunchFailedEvent {
	return LaunchFailedEvent{AbandonedAuto: abandoned, SessionID: sessionID}
}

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
