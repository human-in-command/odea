package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

type AccessLinkRequest struct {
	ActorUserID  int64
	ActorLogin   string
	CurrentCode  string
	TargetUserID int64
	RemoteIP     string
	UserAgent    string
}

func (s *Service) CreateAccessLink(ctx context.Context, request AccessLinkRequest) (CreatedAccessLink, error) {
	if err := s.VerifyUserCode(ctx, request.ActorUserID, request.ActorLogin, request.CurrentCode, request.RemoteIP, request.UserAgent); err != nil {
		return CreatedAccessLink{}, err
	}
	token, err := shared.RandomHex(32)
	if err != nil {
		return CreatedAccessLink{}, fmt.Errorf("generate access link code: %w", err)
	}
	now := s.clock.Now().UTC()
	created := CreatedAccessLink{Token: token, Link: domain.AccessLink{
		UserID:          request.TargetUserID,
		CreatedByUserID: request.ActorUserID,
		CreatedAt:       now,
		ExpiresAt:       now.Add(domain.AccessLinkTTL),
	}}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		target, _, err := s.lockAccessLinkAccounts(txCtx, request.TargetUserID, request.ActorUserID)
		if err != nil {
			return err
		}
		created.Login = target.Login
		if err := s.retireAccessLink(txCtx, request.ActorUserID, target, now); err != nil {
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

func (s *Service) lockAccessLinkAccounts(txCtx context.Context, userID, creatorID int64) (account, creator domain.AccountStanding, err error) {
	locked, err := s.stores.AccountStates.LockAccountStandings(txCtx, userID)
	if err != nil {
		return account, creator, fmt.Errorf("lock account %d: %w", userID, err)
	}
	for _, standing := range locked {
		if standing.UserID == userID {
			account = standing
		}
		if standing.UserID == creatorID {
			creator = standing
		}
	}
	return account, creator, nil
}

func (s *Service) retireAccessLink(txCtx context.Context, actorUserID int64, target domain.AccountStanding, now time.Time) error {
	open, err := s.stores.AccessLinks.OpenAccessLink(txCtx, target.UserID)
	if err != nil {
		return err
	}
	retire, err := domain.PlanAccessLinkCreation(actorUserID, target, open, now)
	if err != nil || !retire {
		return err
	}
	closed := open.Closed(actorUserID, now)
	if err := s.stores.AccessLinks.SaveAccessLinkEnd(txCtx, closed); err != nil {
		return err
	}
	return s.stores.AccessLinkAudit.RecordAccessLinkEvent(txCtx, accessLinkEvent(actorUserID, closed, domain.AuditActionAccessLinkExpire, now, "", ""))
}

func accessLinkEvent(actorUserID int64, link domain.AccessLink, action domain.AuditAction, now time.Time, remoteIP, userAgent string) authports.AccessLinkEvent {
	event := authports.AccessLinkEvent{
		ActorUserID: actorUserID, Link: link, Action: action, At: now,
		IP: strings.TrimSpace(remoteIP), Browser: userAgent,
	}
	if event.IP != "" {
		event.Origin = ClassifyOrigin(event.IP)
	}
	return event
}

func (s *Service) ListAccessLinks(ctx context.Context) ([]domain.AccessLink, error) {
	return s.stores.AccessLinks.ListAccessLinks(ctx)
}

func (s *Service) RevokeAccessLink(ctx context.Context, actorUserID, linkID int64) (domain.AccessLink, error) {
	var link domain.AccessLink
	now := s.clock.Now().UTC()
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		found, err := s.stores.AccessLinks.AccessLinkByID(txCtx, linkID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.UnknownAccessLink()
		}
		if err != nil {
			return err
		}
		if _, _, err := s.lockAccessLinkAccounts(txCtx, found.UserID, actorUserID); err != nil {
			return err
		}
		if link, err = s.stores.AccessLinks.AccessLinkByID(txCtx, linkID); err != nil {
			return err
		}
		changed, err := domain.PlanAccessLinkRevocation(link, now)
		if err != nil || !changed {
			return err
		}
		link = link.Closed(actorUserID, now)
		if err := s.stores.AccessLinks.SaveAccessLinkEnd(txCtx, link); err != nil {
			return err
		}
		return s.stores.AccessLinkAudit.RecordAccessLinkEvent(txCtx, accessLinkEvent(actorUserID, link, domain.AuditActionAccessLinkRevoke, now, "", ""))
	})
	if err != nil {
		return domain.AccessLink{}, err
	}
	return link, nil
}
