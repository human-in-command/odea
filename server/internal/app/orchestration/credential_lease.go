package orchestration

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type CredentialLease struct {
	Key         domain.APIKey
	Fingerprint string
}

func (s *Service) LeaseToolAccountCredential(ctx context.Context, actor domain.Actor, accountID int64, request apiv3.CredentialLeaseRequest) (CredentialLease, error) {
	if actor.Kind != domain.ActorMachine || actor.MachineID <= 0 {
		return CredentialLease{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"Only enrolled machine connectors may lease a credential.",
			"Authenticate with a machine X-Odea-Token.",
		)
	}
	if ref := domain.CheckCredentialLeaseRequest(request); ref != nil {
		return CredentialLease{}, ref
	}
	acc, err := s.ownedAccount(ctx, actor.UserID, accountID)
	if err != nil {
		return CredentialLease{}, err
	}
	facts, err := s.credentialLeaseFacts(ctx, actor, acc, request)
	if err != nil {
		return CredentialLease{}, err
	}
	if ref := domain.CheckCredentialLease(facts); ref != nil {
		return CredentialLease{}, ref
	}
	stored, err := s.stores.ManagedCredentials.FindToolAccountCredential(ctx, actor.UserID, accountID)
	if errors.Is(err, domain.ErrNotFound) {
		acc.CredentialState = domain.CredentialStateAbsent
		facts.Account = acc
		return CredentialLease{}, domain.CheckCredentialLease(facts)
	}
	if err != nil {
		return CredentialLease{}, err
	}
	if s.secretKeys == nil {
		return CredentialLease{}, domain.UnreadableCredentialRefusal(acc)
	}
	key, err := domain.OpenToolAccountCredential(*s.secretKeys, actor.UserID, accountID, stored.Envelope)
	if err != nil {
		return CredentialLease{}, domain.UnreadableCredentialRefusal(acc).WithCause(err)
	}
	return CredentialLease{Key: key, Fingerprint: stored.Fingerprint}, nil
}

func (s *Service) ownedAccount(ctx context.Context, ownerUserID, accountID int64) (domain.ToolAccount, error) {
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, ownerUserID)
	if err != nil {
		return domain.ToolAccount{}, domain.ReadFailed(err)
	}
	acc, ok := findOwnerAccountByID(accounts, accountID)
	if !ok {
		return domain.ToolAccount{}, domain.ExplicitAccountNotFoundRefusal(accountID)
	}
	return acc, nil
}

func (s *Service) credentialLeaseFacts(ctx context.Context, actor domain.Actor, acc domain.ToolAccount, request apiv3.CredentialLeaseRequest) (domain.CredentialLeaseFacts, error) {
	choices, err := s.stores.ConnectorConfig.ListInventoryChoicesByMachine(ctx, actor.MachineID)
	if err != nil {
		return domain.CredentialLeaseFacts{}, domain.ReadFailed(err)
	}
	installations, err := s.stores.Installations.ListInstallationsByMachine(ctx, actor.MachineID)
	if err != nil {
		return domain.CredentialLeaseFacts{}, domain.ReadFailed(err)
	}
	declaration := domain.ReadCapabilities(acc.Capabilities).Machines[actor.MachineName]
	facts := domain.CredentialLeaseFacts{
		Request:        request,
		Account:        acc,
		MachineID:      actor.MachineID,
		MachineAllowed: domain.MachineAllowedForAccount(acc, declaration, choices),
		Installations:  installations,
	}
	switch request.Purpose {
	case apiv3.CredentialLeaseLaunch, apiv3.CredentialLeaseProbe:
		facts.Action, facts.ActionMachineID, err = s.leasedAction(ctx, request.ActionID)
	case apiv3.CredentialLeaseWake:
		facts.Session, err = s.leasedSession(ctx, request.SessionID)
	case apiv3.CredentialLeaseQuotaRead:
		facts.ReadingSlot = s.quotaSlots.Holds(acc.ID, actor.MachineName, s.clock.Now().UTC())
	}
	return facts, err
}

func (s *Service) leasedAction(ctx context.Context, actionID int64) (*domain.Action, int64, error) {
	act, err := s.stores.Actions.GetActionByID(ctx, actionID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	machineID, _, err := s.stores.Actions.GetActionOwnership(ctx, actionID)
	if err != nil {
		return nil, 0, err
	}
	return &act, machineID, nil
}

func (s *Service) leasedSession(ctx context.Context, sessionID int64) (*domain.SessionDetail, error) {
	sess, err := s.sessions.GetSessionByID(ctx, sessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sess, nil
}
