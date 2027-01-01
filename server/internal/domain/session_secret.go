package domain

import (
	"crypto/subtle"

	"odea/shared/apiv3"
)

type SessionPresentationVerdict string

const (
	SessionPresentationAccepted SessionPresentationVerdict = "accepted"
	SessionPresentationMissing  SessionPresentationVerdict = "missing"
	SessionPresentationMismatch SessionPresentationVerdict = "mismatch"
)

func AllSessionPresentationVerdicts() []SessionPresentationVerdict {
	return []SessionPresentationVerdict{
		SessionPresentationAccepted, SessionPresentationMissing, SessionPresentationMismatch,
	}
}

func (v SessionPresentationVerdict) RefusalCode() apiv3.RefusalCode {
	switch v {
	case SessionPresentationMissing:
		return apiv3.CodeSessionSecretRequired
	case SessionPresentationMismatch:
		return apiv3.CodeSessionSecretInvalid
	}
	return ""
}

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

type SessionDeclarationAction string

const (
	SessionDeclarationAttach              SessionDeclarationAction = "attach"
	SessionDeclarationAttachAndBind       SessionDeclarationAction = "attach_and_bind"
	SessionDeclarationCreate              SessionDeclarationAction = "create"
	SessionDeclarationCreateAndResume     SessionDeclarationAction = "create_and_resume"
	SessionDeclarationCreateWithoutResume SessionDeclarationAction = "create_without_resume"
	SessionDeclarationRefuse              SessionDeclarationAction = "refuse"
)

func AllSessionDeclarationActions() []SessionDeclarationAction {
	return []SessionDeclarationAction{
		SessionDeclarationAttach, SessionDeclarationAttachAndBind, SessionDeclarationCreate,
		SessionDeclarationCreateAndResume, SessionDeclarationCreateWithoutResume, SessionDeclarationRefuse,
	}
}

type SessionDeclarationFound struct {
	Exists     bool
	SecretHash string
}

type SessionDeclarationDecision struct {
	Action      SessionDeclarationAction
	Outcome     apiv3.SessionSecretOutcome
	RefusalCode apiv3.RefusalCode
}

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

// A resumed session takes a secret, so current is required.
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

// A session created without resuming a protected one inherits nothing from it, by a launch either.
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

// Only that presence is read: the hash itself never leaves the database layer.
func SessionIdentityProofOf(secretBound bool) apiv3.SessionIdentityProof {
	if secretBound {
		return apiv3.SessionProofSessionSecret
	}
	return apiv3.SessionProofMachineToken
}
