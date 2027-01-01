package auth

import (
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

// checkSessionPresentation applies domain.JudgeSessionPresentation to a call
// made as sess. A malformed value is hashed like any other, so it is refused as
// a wrong secret and never read as "nothing was sent".
func checkSessionPresentation(sess domain.SessionDetail, creds authports.AuthCredentials) error {
	presented := ""
	if raw := creds.RawSessionSecret(); raw != "" {
		presented = string(domain.HashSessionSecret(apiv3.SessionSecret(raw)))
	}
	verdict := domain.JudgeSessionPresentation(string(sess.SecretHash), presented)
	switch verdict {
	case domain.SessionPresentationAccepted:
		return nil
	case domain.SessionPresentationMissing:
		return domain.Unauthorized(
			verdict.RefusalCode(),
			"This session is protected: a call made in its name must carry its secret.",
			"Send the secret this session was declared with in "+apiv3.SessionSecretHeader+". If it is lost, declare a new session with another session_key.",
		)
	default:
		return refuseSessionSecret(verdict)
	}
}

func refuseSessionSecret(verdict domain.SessionPresentationVerdict) error {
	return domain.Unauthorized(
		verdict.RefusalCode(),
		"The secret sent is not the secret of this session.",
		"Send the secret this session was declared with in "+apiv3.SessionSecretHeader+"; after an answer session_secret_outcome \"kept\", it is the one sent as previous_session_secret. If it is lost, declare a new session with another session_key.",
	)
}

func chooseRelay(relays []domain.SessionDetail, creds authports.AuthCredentials, machineID int64) (domain.SessionDetail, error) {
	var presented domain.SessionSecretHash
	if raw := creds.RawSessionSecret(); raw != "" {
		presented = domain.HashSessionSecret(apiv3.SessionSecret(raw))
	}
	chosen, unproven := domain.ChooseRelayByCode(relays, machineID, presented)
	if unproven {
		return domain.SessionDetail{}, refuseSessionSecret(domain.SessionPresentationMismatch)
	}
	return chosen, nil
}
