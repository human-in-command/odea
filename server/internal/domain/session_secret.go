package domain

import (
	"crypto/subtle"

	"odea/shared/apiv3"
)

// SessionPresentationVerdict is the answer of the rule that compares the
// secret presented on a call with the one the session was bound to.
type SessionPresentationVerdict string

const (
	SessionPresentationAccepted SessionPresentationVerdict = "accepted"
	SessionPresentationMissing  SessionPresentationVerdict = "missing"
	SessionPresentationMismatch SessionPresentationVerdict = "mismatch"
)

// AllSessionPresentationVerdicts returns the closed list of verdicts.
func AllSessionPresentationVerdicts() []SessionPresentationVerdict {
	return []SessionPresentationVerdict{
		SessionPresentationAccepted, SessionPresentationMissing, SessionPresentationMismatch,
	}
}

// RefusalCode returns the refusal that goes with the verdict, or "" when the
// call is accepted.
func (v SessionPresentationVerdict) RefusalCode() apiv3.RefusalCode {
	switch v {
	case SessionPresentationMissing:
		return apiv3.CodeSessionSecretRequired
	case SessionPresentationMismatch:
		return apiv3.CodeSessionSecretInvalid
	}
	return ""
}

// JudgeSessionPresentation decides whether a call made as a session carries
// the right secret. Both arguments are secret hashes: expected is the hash the
// session is bound to ("" when the session is not protected), presented is the
// hash of the value sent ("" when nothing was sent).
func JudgeSessionPresentation(expected, presented string) SessionPresentationVerdict {
	if expected == "" {
		return SessionPresentationAccepted
	}
	if presented == "" {
		return SessionPresentationMissing
	}
	if hashesEqual(expected, presented) {
		return SessionPresentationAccepted
	}
	return SessionPresentationMismatch
}

// SessionDeclarationAction is what a declaration does with the sessions found
// for its key.
type SessionDeclarationAction string

const (
	// Attach to the open session, nothing to bind.
	SessionDeclarationAttach SessionDeclarationAction = "attach"
	// Attach to the open session and bind the presented secret to it.
	SessionDeclarationAttachAndBind SessionDeclarationAction = "attach_and_bind"
	// Create a new session; nothing to resume.
	SessionDeclarationCreate SessionDeclarationAction = "create"
	// Create a new session that inherits from the resumable one.
	SessionDeclarationCreateAndResume SessionDeclarationAction = "create_and_resume"
	// Create a new session that inherits nothing (the resumable one is protected and unproven).
	SessionDeclarationCreateWithoutResume SessionDeclarationAction = "create_without_resume"
	// Refuse the declaration.
	SessionDeclarationRefuse SessionDeclarationAction = "refuse"
)

// AllSessionDeclarationActions returns the closed list of actions.
func AllSessionDeclarationActions() []SessionDeclarationAction {
	return []SessionDeclarationAction{
		SessionDeclarationAttach, SessionDeclarationAttachAndBind, SessionDeclarationCreate,
		SessionDeclarationCreateAndResume, SessionDeclarationCreateWithoutResume, SessionDeclarationRefuse,
	}
}

// SessionDeclarationFound describes a session found for a declaration's key.
type SessionDeclarationFound struct {
	Exists bool
	// SecretHash is the hash the session is bound to; "" when not protected.
	SecretHash string
}

// SessionDeclarationDecision is the answer of JudgeSessionDeclaration.
type SessionDeclarationDecision struct {
	Action SessionDeclarationAction
	// Outcome is what the response tells about the secret; "" on a refusal.
	Outcome apiv3.SessionSecretOutcome
	// RefusalCode is set only when Action is refuse.
	RefusalCode apiv3.RefusalCode
}

// JudgeSessionDeclaration decides what a declaration does. open is the open
// session of the key, resumable the last closed one (used only when none is
// open). current and previous are the hashes of the secret the session will
// carry and of the one already known for the key; "" when not sent.
func JudgeSessionDeclaration(open, resumable SessionDeclarationFound, current, previous string) SessionDeclarationDecision {
	adopt := adoptedOrNone(current)
	switch {
	case open.Exists:
		return judgeOpenDeclaration(open.SecretHash, current, previous)
	case resumable.Exists && resumable.SecretHash == "":
		return SessionDeclarationDecision{Action: SessionDeclarationCreateAndResume, Outcome: adopt}
	case resumable.Exists:
		if provesResumption(resumable.SecretHash, current, previous) {
			return SessionDeclarationDecision{Action: SessionDeclarationCreateAndResume, Outcome: apiv3.SessionSecretAdopted}
		}
		return SessionDeclarationDecision{Action: SessionDeclarationCreateWithoutResume, Outcome: adopt}
	}
	return SessionDeclarationDecision{Action: SessionDeclarationCreate, Outcome: adopt}
}

// provesResumption reports whether a declaration proves it continues the closed
// session bound to bound. A resumed session takes a secret, so current is
// required; either current or previous may be the proof, as for an open session.
// current is the bound one when the reply to the earlier declaration was lost.
func provesResumption(bound, current, previous string) bool {
	if current == "" {
		return false
	}
	return hashesEqual(bound, current) || (previous != "" && hashesEqual(bound, previous))
}

func judgeOpenDeclaration(bound, current, previous string) SessionDeclarationDecision {
	if bound == "" {
		if current != "" {
			return SessionDeclarationDecision{Action: SessionDeclarationAttachAndBind, Outcome: apiv3.SessionSecretAdopted}
		}
		return SessionDeclarationDecision{Action: SessionDeclarationAttach, Outcome: apiv3.SessionSecretNone}
	}
	if current != "" && hashesEqual(bound, current) {
		return SessionDeclarationDecision{Action: SessionDeclarationAttach, Outcome: apiv3.SessionSecretAdopted}
	}
	if previous != "" && hashesEqual(bound, previous) {
		return SessionDeclarationDecision{Action: SessionDeclarationAttach, Outcome: apiv3.SessionSecretKept}
	}
	return SessionDeclarationDecision{Action: SessionDeclarationRefuse, RefusalCode: apiv3.CodeSessionProofRequired}
}

// SessionMayTakeLaunch reports whether a declared session may take over a
// launch, and with it the role, lineage and threads the launch hands on. state
// is the relaunch state of the session, closed the last closed session of its
// key. A session created without resuming a protected one inherits nothing from
// it, by a launch either. When closed is not protected, nothing changes.
func SessionMayTakeLaunch(state RelaunchState, closed SessionDeclarationFound) bool {
	return !closed.Exists || closed.SecretHash == "" || state == RelaunchStateRestarted
}

func adoptedOrNone(current string) apiv3.SessionSecretOutcome {
	if current == "" {
		return apiv3.SessionSecretNone
	}
	return apiv3.SessionSecretAdopted
}

func hashesEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// SessionIdentityProofOf says what proves the identity of a session, from
// whether a secret hash is bound to it. Only that presence is read: the hash
// itself never leaves the database layer.
func SessionIdentityProofOf(secretBound bool) apiv3.SessionIdentityProof {
	if secretBound {
		return apiv3.SessionProofSessionSecret
	}
	return apiv3.SessionProofMachineToken
}
