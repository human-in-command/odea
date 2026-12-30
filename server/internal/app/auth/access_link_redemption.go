package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type AccessLinkRedemption struct {
	Token     string
	NewCode   string
	RemoteIP  string
	UserAgent string
}

func (s *Service) RedeemAccessLink(ctx context.Context, redemption AccessLinkRedemption) (string, error) {
	ip := strings.TrimSpace(redemption.RemoteIP)
	keys := loginRateLimitKeys(ip, "", ClassifyOrigin(ip))
	now := s.clock.Now().UTC()
	if err := s.loginLockedError(ctx, keys, now); err != nil {
		return "", err
	}
	tokenHash := shared.SHA256Hex(strings.TrimSpace(redemption.Token))
	link, err := s.stores.AccessLinks.AccessLinkByHash(ctx, tokenHash)
	if errors.Is(err, domain.ErrNotFound) {
		return "", s.accessLinkRefusal(ctx, keys, nil, redemption, now)
	}
	if err != nil {
		return "", err
	}
	if link.State(now) != domain.AccessLinkPending {
		return "", s.accessLinkRefusal(ctx, keys, &link.UserID, redemption, now)
	}
	next := shared.NormalizePersonalCode(redemption.NewCode)
	if refusal := domain.ValidatePersonalCode(next); refusal != nil {
		return "", refusal
	}
	factor, err := shared.HashPersonalCode(next)
	if err != nil {
		return "", fmt.Errorf("hash personal code: %w", err)
	}
	login, err := s.spendAccessLink(ctx, link, tokenHash, factor, redemption, now)
	var refusal *domain.Refusal
	if errors.As(err, &refusal) && refusal.Code == apiv3.CodeInvalidAccessLink {
		return "", s.accessLinkRefusal(ctx, keys, &link.UserID, redemption, now)
	}
	return login, err
}

func (s *Service) spendAccessLink(ctx context.Context, found domain.AccessLink, tokenHash string, factor []byte, redemption AccessLinkRedemption, now time.Time) (string, error) {
	var login string
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		userID := found.UserID
		account, creator, err := s.lockAccessLinkAccounts(txCtx, userID, found.CreatedByUserID)
		if err != nil {
			return err
		}
		link, err := s.stores.AccessLinks.AccessLinkByHash(txCtx, tokenHash)
		if err != nil {
			return err
		}
		if err := domain.PlanAccessLinkUse(link, account, creator, now); err != nil {
			return err
		}
		login = account.Login
		link.UsedAt = &now
		if err := s.stores.AccessLinks.SaveAccessLinkEnd(txCtx, link); err != nil {
			return err
		}
		if err := s.stores.Sessions.UpsertCodeAuthFactor(txCtx, userID, factor); err != nil {
			return err
		}
		if err := s.stores.AccountStates.DeleteAllUISessions(txCtx, userID); err != nil {
			return err
		}
		if err := s.stores.PasskeySecurity.InsertAuthFactorAlert(txCtx, authFactorAlert(userID, now,
			domain.AuthFactorActionChanged, domain.AuthFactorKindCode, redemption.RemoteIP, redemption.UserAgent)); err != nil {
			return err
		}
		return s.stores.AccessLinkAudit.RecordAccessLinkEvent(txCtx, accessLinkEvent(userID, link,
			domain.AuditActionAccessLinkUse, now, redemption.RemoteIP, redemption.UserAgent))
	})
	if err != nil {
		return "", err
	}
	return login, nil
}

func (s *Service) accessLinkRefusal(ctx context.Context, keys []loginRateLimitKey, userID *int64, redemption AccessLinkRedemption, now time.Time) error {
	ip := strings.TrimSpace(redemption.RemoteIP)
	_ = s.stores.Sessions.RecordUILogin(ctx, userID, false, ip, ClassifyOrigin(ip), redemption.UserAgent, string(domain.LoginMethodAccessLink))
	if lockSec := s.recordLoginFailure(ctx, keys, now); lockSec > 0 {
		return domain.NewRefusal(
			statusTooManyRequests,
			apiv3.CodeLocked,
			fmt.Sprintf("Too many failed attempts: locked for %d s.", lockSec),
			"Wait for the lockout period to expire before trying again.",
		).WithRetryAfter(lockSec)
	}
	return domain.UnusableAccessLink()
}
