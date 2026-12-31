package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) RecoverAccessLink(ctx context.Context, login string) (CreatedAccessLink, error) {
	user, err := s.stores.Users.GetUserByLogin(ctx, strings.TrimSpace(login))
	if errors.Is(err, domain.ErrNotFound) {
		return CreatedAccessLink{}, domain.UnknownRecoveryLogin(login)
	}
	if err != nil {
		return CreatedAccessLink{}, fmt.Errorf("find account to recover: %w", err)
	}
	token, err := shared.RandomHex(32)
	if err != nil {
		return CreatedAccessLink{}, fmt.Errorf("generate access link code: %w", err)
	}
	now := s.clock.Now().UTC()
	created := CreatedAccessLink{Token: token, Login: user.Login, Link: domain.AccessLink{
		UserID:          user.ID,
		CreatedByUserID: user.ID,
		CreatedAt:       now,
		ExpiresAt:       now.Add(domain.AccessLinkTTL),
	}}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		account, _, err := s.lockAccessLinkAccounts(txCtx, user.ID, user.ID)
		if err != nil {
			return err
		}
		open, err := s.stores.AccessLinks.OpenAccessLink(txCtx, user.ID)
		if err != nil {
			return err
		}
		ending, err := domain.PlanAccessLinkRecovery(account, open, now)
		if err != nil {
			return err
		}
		if ending != "" {
			closed := *open
			closed.RevokedAt = &now
			if err := s.stores.AccessLinks.SaveAccessLinkEnd(txCtx, closed); err != nil {
				return err
			}
			if err := s.stores.AccessLinkAudit.RecordAccessLinkEvent(txCtx, accessLinkEvent(0, closed, ending, now, "", "")); err != nil {
				return err
			}
		}
		created.Link.ID, err = s.stores.AccessLinks.InsertAccessLink(txCtx, created.Link, shared.SHA256Hex(token))
		if err != nil {
			return err
		}
		return s.stores.AccessLinkAudit.RecordAccessLinkEvent(txCtx, accessLinkEvent(0, created.Link,
			domain.AuditActionAccessLinkCreate, now, "", ""))
	})
	if err != nil {
		return CreatedAccessLink{}, err
	}
	return created, nil
}
