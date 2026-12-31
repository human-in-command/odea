package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

type AdministrationAccountRequest struct {
	ActorUserID int64
	ActorLogin  string
	CurrentCode string
	Login       string
	DisplayName string
	RemoteIP    string
	UserAgent   string
}

func (s *Service) CreateAdministrationAccount(ctx context.Context, request AdministrationAccountRequest) (CreatedAccessLink, error) {
	login, refusal := domain.ValidateLogin(request.Login)
	if refusal != nil {
		return CreatedAccessLink{}, refusal
	}
	displayName, refusal := domain.ValidateDisplayName(request.DisplayName)
	if refusal != nil {
		return CreatedAccessLink{}, refusal
	}
	if err := s.VerifyUserCode(ctx, request.ActorUserID, request.ActorLogin, request.CurrentCode, request.RemoteIP, request.UserAgent); err != nil {
		return CreatedAccessLink{}, err
	}
	token, err := shared.RandomHex(32)
	if err != nil {
		return CreatedAccessLink{}, fmt.Errorf("generate access link code: %w", err)
	}
	now := s.clock.Now().UTC()
	created := CreatedAccessLink{Token: token, Login: login, Link: domain.AccessLink{
		CreatedByUserID: request.ActorUserID,
		CreatedAt:       now,
		ExpiresAt:       now.Add(domain.AccessLinkTTL),
	}}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		_, creator, err := s.lockAccessLinkAccounts(txCtx, request.ActorUserID, request.ActorUserID)
		if err != nil {
			return err
		}
		if refusal := domain.PlanAdministrationAccountCreation(creator); refusal != nil {
			return refusal
		}
		account, err := s.stores.Provisioning.CreateUser(txCtx, domain.User{
			Login: login, DisplayName: displayName, PlatformAdmin: true, Kind: domain.AccountKindAdministration,
		})
		if errors.Is(err, domain.ErrConflict) {
			return domain.LoginTaken(login)
		}
		if err != nil {
			return err
		}
		created.Link.UserID = account.ID
		if err := s.recordAdministrationAccount(txCtx, request.ActorUserID, account, now); err != nil {
			return err
		}
		created.Link.ID, err = s.stores.AccessLinks.InsertAccessLink(txCtx, created.Link, shared.SHA256Hex(token))
		if err != nil {
			return err
		}
		return s.stores.AccessLinkAudit.RecordAccessLinkEvent(txCtx, accessLinkEvent(request.ActorUserID, created.Link,
			domain.AuditActionAccessLinkCreate, now, "", ""))
	})
	if err != nil {
		return CreatedAccessLink{}, err
	}
	return created, nil
}

func (s *Service) recordAdministrationAccount(txCtx context.Context, actorUserID int64, account domain.User, now time.Time) error {
	details, err := json.Marshal(setupAuditDetails{Login: account.Login})
	if err != nil {
		return fmt.Errorf("marshal administration account details: %w", err)
	}
	entries := make([]domain.AuditLogEntry, 0, 2)
	for _, action := range []domain.AuditAction{domain.AuditActionUserCreate, domain.AuditActionAdministratorGrant} {
		entries = append(entries, domain.AuditLogEntry{
			At: now, ActorKind: domain.AuditActorUser, ActorUserID: &actorUserID,
			Action: string(action), ObjectType: "user", ObjectID: &account.ID, Details: details,
		})
	}
	return s.stores.Provisioning.RecordAdminEntries(txCtx, entries)
}
