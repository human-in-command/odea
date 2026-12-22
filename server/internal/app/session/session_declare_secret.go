package session

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// This file applies domain.JudgeSessionDeclaration to a declaration. It holds
// no rule of its own: it reads the sessions the rule needs and does what the
// rule answers.

func judgeDeclaration(open, resumable domain.SessionDeclarationFound, in DeclareSessionInput) domain.SessionDeclarationDecision {
	return domain.JudgeSessionDeclaration(open, resumable, string(in.SecretHash), string(in.PreviousSecretHash))
}

func foundForDeclaration(sess domain.SessionDetail) domain.SessionDeclarationFound {
	return domain.SessionDeclarationFound{Exists: true, SecretHash: string(sess.SecretHash)}
}

// proveOpenSessionInTx judges a declaration that found an open session and
// binds the secret sent when the session has none. It runs before any other
// write, so a refused declaration writes nothing.
func (s *Service) proveOpenSessionInTx(ctx context.Context, open domain.SessionDetail, in DeclareSessionInput) (domain.SessionDetail, domain.SessionDeclarationDecision, error) {
	decision := judgeDeclaration(foundForDeclaration(open), domain.SessionDeclarationFound{}, in)
	if decision.Action == domain.SessionDeclarationAttachAndBind {
		bound, err := s.stores.Secrets.SetSecretHashIfEmpty(ctx, open.ID, in.SecretHash)
		if err != nil {
			return domain.SessionDetail{}, domain.SessionDeclarationDecision{}, err
		}
		if !bound {
			// Another declaration bound its secret since the read: judge again
			// against the hash that is really stored.
			if open, err = s.stores.Queries.GetSessionByID(ctx, open.ID); err != nil {
				return domain.SessionDetail{}, domain.SessionDeclarationDecision{}, err
			}
			decision = judgeDeclaration(foundForDeclaration(open), domain.SessionDeclarationFound{}, in)
		}
	}
	if decision.Action == domain.SessionDeclarationRefuse {
		return domain.SessionDetail{}, domain.SessionDeclarationDecision{}, declarationRefused(decision.RefusalCode)
	}
	return open, decision, nil
}

// judgeNewSessionInTx judges a declaration that found no open session. The
// returned session is the one to resume; it is empty when there is none.
func (s *Service) judgeNewSessionInTx(ctx context.Context, agentID int64, sessionKey string, in DeclareSessionInput) (domain.SessionDetail, domain.SessionDeclarationDecision, error) {
	var (
		resumable domain.SessionDetail
		found     domain.SessionDeclarationFound
	)
	if sessionKey != "" {
		closed, err := s.stores.Queries.FindResumableSession(ctx, agentID, sessionKey)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDetail{}, domain.SessionDeclarationDecision{}, err
		}
		if err == nil {
			resumable, found = closed, foundForDeclaration(closed)
		}
	}
	return resumable, judgeDeclaration(domain.SessionDeclarationFound{}, found, in), nil
}

// ungrantedByDecision says what the declaration asked for and did not get.
func ungrantedByDecision(decision domain.SessionDeclarationDecision, in DeclareSessionInput) []domain.SessionIgnoredField {
	switch {
	case decision.Action == domain.SessionDeclarationCreateWithoutResume:
		return []domain.SessionIgnoredField{{
			Field: "session_key",
			Why:   "The last session of this session_key is protected, so this new session inherits nothing from it. Resuming it takes its secret in previous_session_secret and a secret for the new session in session_secret.",
		}}
	case decision.Outcome == apiv3.SessionSecretKept && in.SecretHash != "":
		return []domain.SessionIgnoredField{{
			Field: "session_secret",
			Why:   "The session was already open: it keeps the secret sent as previous_session_secret.",
		}}
	}
	return nil
}

func declarationRefused(code apiv3.RefusalCode) error {
	return domain.Forbidden(
		code,
		"This session_key already has an open session, protected by a secret that this declaration does not prove.",
		"Declare again with the secret of that session in session_secret, or in previous_session_secret if session_secret carries a new one.",
	)
}
