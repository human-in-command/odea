package messaging

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) nonParticipantRecipientError(txCtx context.Context, actor domain.Actor, th domain.Thread, author resolvedActorIdentity, in PostMessageInput, raw string, t resolvedTarget, loader *lazyPostParts) error {
	parts, pErr := loader.load(txCtx)
	if pErr == nil && isSelfTarget(author, t) && len(in.RequestRecipients) == 1 && !hasOtherAgentSession(parts, author, t.agentID) {
		return selfTargetRefusal(actor)
	}
	whatToDo := "Invite the recipient to the thread before sending them a request."
	if pErr == nil {
		whatToDo = otherSessionHint(parts, actor, t)
	}
	return domain.InvalidInput(
		apiv3.CodeRecipientNotParticipant,
		fmt.Sprintf("Recipient %q is not a participant of thread %d.", raw, th.ID),
		whatToDo,
	)
}

// isSelfTarget reports whether target refers to the sender itself (same
// session, or same agent without naming another session).
func isSelfTarget(author resolvedActorIdentity, target resolvedTarget) bool {
	if target.agentID != author.agentID {
		return false
	}
	if target.sessionID == nil {
		return true
	}
	return author.sessionID != nil && *target.sessionID == *author.sessionID
}

// allSelfTargets reports whether every resolved recipient is the sender itself.
func allSelfTargets(author resolvedActorIdentity, targets []resolvedTarget) bool {
	if len(targets) == 0 {
		return false
	}
	for _, t := range targets {
		if !isSelfTarget(author, t) {
			return false
		}
	}
	return true
}

func hasOtherAgentSession(parts []domain.ThreadParticipant, author resolvedActorIdentity, agentID int64) bool {
	for _, p := range parts {
		if p.AgentID != agentID || p.SessionID == nil {
			continue
		}
		if author.sessionID != nil && *p.SessionID == *author.sessionID {
			continue
		}
		return true
	}
	return false
}

func selfTargetRefusal(actor domain.Actor) error {
	whatToDo := "Address another participant, or use odea handoff <session> --level <tier> to change a session's level, model, or tool."
	if actor.Kind == domain.ActorSession {
		sessionRef := "<session>"
		if actor.SessionCode != "" {
			sessionRef = actor.SessionCode
		}
		whatToDo = "Address another participant, or to change your own session's level, model, or tool run: odea handoff " + sessionRef + " --level <tier> (see odea help handoff)."
	}
	return domain.Conflict(
		apiv3.CodeSelfTarget,
		"A request cannot be addressed only to its own sender.",
		whatToDo,
	)
}
