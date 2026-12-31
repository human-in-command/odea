package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const accountReferenceBytes = 8

func (s *Service) SetContentKeyState(state domain.ContentKeyState) {
	s.contentKeyState = state
}

func (s *Service) SetCredentialProbeRequester(request func(ctx context.Context, ownerUserID, accountID int64)) {
	s.probeCredential = request
}

func (s *Service) requestProbe(ctx context.Context, ownerUserID, accountID int64) {
	if s.probeCredential != nil {
		s.probeCredential(ctx, ownerUserID, accountID)
	}
}

func (s *Service) CreateAPIKeySubscription(ctx context.Context, actor domain.Actor, provider, label string, key domain.APIKey) (domain.ManagedCredentialStatus, error) {
	write, err := s.credentialWrite(actor, key)
	if err != nil {
		return domain.ManagedCredentialStatus{}, err
	}
	reference := make([]byte, accountReferenceBytes)
	if _, err := rand.Read(reference); err != nil {
		return domain.ManagedCredentialStatus{}, fmt.Errorf("draw account reference: %w", err)
	}
	acc, ref := domain.NewManagedToolAccount(write.OwnerUserID, provider, label, hex.EncodeToString(reference), key)
	if ref != nil {
		return domain.ManagedCredentialStatus{}, ref
	}
	status, err := s.stores.ToolAccountCredentials.CreateManagedToolAccount(ctx, acc, write)
	if err == nil {
		s.requestProbe(ctx, write.OwnerUserID, status.AccountID)
	}
	return status, err
}

func (s *Service) StoreToolAccountCredential(ctx context.Context, actor domain.Actor, accountID int64, key domain.APIKey) (domain.ManagedCredentialStatus, error) {
	write, err := s.credentialWrite(actor, key)
	if err != nil {
		return domain.ManagedCredentialStatus{}, err
	}
	status, err := s.stores.ToolAccountCredentials.StoreToolAccountCredential(ctx, accountID, write)
	if err == nil {
		s.requestProbe(ctx, write.OwnerUserID, status.AccountID)
	}
	return status, unknownToolAccount(err)
}

func (s *Service) RemoveToolAccountCredential(ctx context.Context, actor domain.Actor, accountID int64) (domain.ManagedCredentialStatus, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return domain.ManagedCredentialStatus{}, err
	}
	status, err := s.stores.ToolAccountCredentials.RemoveToolAccountCredential(ctx, accountID, uiports.ToolAccountCredentialWrite{
		OwnerUserID: userID, DecidedAt: s.clock.Now().UTC(),
	})
	return status, unknownToolAccount(err)
}

func (s *Service) credentialWrite(actor domain.Actor, key domain.APIKey) (uiports.ToolAccountCredentialWrite, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.ToolAccountCredentialWrite{}, err
	}
	if ref := domain.CheckCredentialKeyLasts(s.contentKeyState); ref != nil {
		return uiports.ToolAccountCredentialWrite{}, ref
	}
	return uiports.ToolAccountCredentialWrite{
		OwnerUserID: userID,
		DecidedAt:   s.clock.Now().UTC(),
		Seal: func(acc domain.ToolAccount) (domain.SealedToolAccountCredential, error) {
			return domain.SealToolAccountCredential(s.secretKeys, userID, acc.ID, key)
		},
	}, nil
}

func unknownToolAccount(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
	}
	return err
}
