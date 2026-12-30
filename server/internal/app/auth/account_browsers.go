package auth

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) bestEffortRecordBrowserUse(ctx context.Context, session domain.UISession, now time.Time) {
	if s.stores.Browsers == nil || !domain.IsFirstUseOfDay(session.LastUsedOn, now) {
		return
	}
	_ = s.stores.Browsers.RecordBrowserSessionUse(ctx, session.TokenHash, domain.UseDay(now))
}

func (s *Service) ListBrowserSessions(ctx context.Context, userID int64, cookieToken string) ([]domain.BrowserSession, error) {
	current, err := currentBrowserHash(cookieToken)
	if err != nil {
		return nil, err
	}
	items, err := s.stores.Browsers.ListBrowserSessions(ctx, userID, current, s.clock.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("list browsers of user %d: %w", userID, err)
	}
	return items, nil
}

func (s *Service) SignOutBrowser(ctx context.Context, userID, browserID int64, cookieToken string) error {
	current, err := currentBrowserHash(cookieToken)
	if err != nil {
		return err
	}
	found, err := s.stores.Browsers.DeleteOtherBrowserSession(ctx, userID, browserID, current)
	if err != nil {
		return fmt.Errorf("sign out a browser of user %d: %w", userID, err)
	}
	if !found {
		return domain.NotFound(
			apiv3.CodeNotFound,
			"None of your other browsers has this number.",
			"Reload the list of open browsers.",
		)
	}
	return nil
}

func (s *Service) SignOutOtherBrowsers(ctx context.Context, userID int64, cookieToken string) (int64, error) {
	current, err := currentBrowserHash(cookieToken)
	if err != nil {
		return 0, err
	}
	count, err := s.stores.Browsers.DeleteOtherBrowserSessions(ctx, userID, current)
	if err != nil {
		return 0, fmt.Errorf("sign out the other browsers of user %d: %w", userID, err)
	}
	return count, nil
}

func currentBrowserHash(cookieToken string) (string, error) {
	if cookieToken == "" {
		return "", domain.Forbidden(
			apiv3.CodeNotOperator,
			"Only a signed-in browser can see and close the open browsers.",
			"Sign in to the web interface and do it there.",
		)
	}
	return shared.SHA256Hex(cookieToken), nil
}
