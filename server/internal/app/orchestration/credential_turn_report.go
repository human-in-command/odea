package orchestration

import (
	"context"
	"errors"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type turnCredentialReport struct {
	SessionKey  string
	Fingerprint string
	Failure     string
}

func (s *Service) recordTurnCredential(ctx context.Context, actor domain.Actor, report turnCredentialReport) error {
	fingerprint := strings.TrimSpace(report.Fingerprint)
	if fingerprint == "" || actor.Kind != domain.ActorMachine || actor.MachineID <= 0 || s.stores.ManagedCredentials == nil {
		return nil
	}
	state, said := domain.CredentialStateValid, true
	if report.Failure != "" {
		state, said = domain.CredentialStateAfterTurnFailure(apiv3.TurnFailureKind(report.Failure))
	}
	if !said {
		return nil
	}
	sess, err := s.sessions.FindActiveSessionByKey(ctx, actor.MachineID, strings.TrimSpace(report.SessionKey))
	if errors.Is(err, domain.ErrNotFound) || err == nil && sess.ToolAccountID == nil {
		return nil
	}
	if err != nil {
		return err
	}
	return s.stores.ManagedCredentials.RecordCredentialState(ctx, *sess.ToolAccountID, fingerprint, state)
}
