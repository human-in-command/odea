package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

type TerminationAsk struct {
	RequesterOpen          bool
	TargetSessionID        int64
	TargetMachineID        int64
	TargetOwnerUserID      int64
	TargetOpen             bool
	ActorLineage           []int64
	TargetLaunchRequesters []int64
}

func CheckTerminationAsk(actor Actor, ask TerminationAsk) *Refusal {
	if actor.Kind != ActorSession || actor.SessionID <= 0 || !ask.RequesterOpen {
		return Forbidden(apiv3.CodeSessionRequired,
			"Only an open session may ask for another session to be ended.",
			"Call from an active session.")
	}
	if actor.UserID != ask.TargetOwnerUserID {
		return NotFound(apiv3.CodeUnknownSession,
			fmt.Sprintf("Session %d was not found.", ask.TargetSessionID),
			"Verify the session identifier.")
	}
	if !ask.TargetOpen {
		return Conflict(apiv3.CodeSessionEnded,
			fmt.Sprintf("Session %d has already ended.", ask.TargetSessionID),
			"No request is needed.")
	}
	if CanTerminateSession(actor, ask.TargetSessionID, ask.TargetMachineID, ask.ActorLineage, ask.TargetLaunchRequesters) {
		return Conflict(apiv3.CodeTerminationAllowed,
			fmt.Sprintf("You may end session %d yourself.", ask.TargetSessionID),
			"Terminate it directly instead of asking.")
	}
	return nil
}

type TerminationLauncher struct {
	SessionID int64
	Handle    string
	Open      bool
}

func NotLauncherRefusal(targetSessionID int64, launcher TerminationLauncher) *Refusal {
	why := fmt.Sprintf("Session %d can only be terminated by its owner/operator, by the session that spawned it, or by itself.", targetSessionID)
	ask := fmt.Sprintf(`odea terminate %d --ask-human "<reason>"`, targetSessionID)
	if launcher.SessionID > 0 && launcher.Open {
		name := fmt.Sprintf("session %d", launcher.SessionID)
		if launcher.Handle != "" {
			name += " (" + launcher.Handle + ")"
		}
		return Forbidden(CodeNotLauncher, why, fmt.Sprintf(
			"Ask %s, which launched session %d and is still open, to end session %d in the thread you share. If it cannot, ask the owner with: %s",
			name, targetSessionID, targetSessionID, ask))
	}
	return Forbidden(CodeNotLauncher, why, fmt.Sprintf(
		"The session that launched session %d is closed or unknown: ask the owner with: %s", targetSessionID, ask))
}
