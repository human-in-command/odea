package machines

import (
	"context"
	"errors"
	"log/slog"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

func (s *Service) readLaunchRules(ctx context.Context, machines []machinesports.OverviewMachineRow) (map[int64]*domain.OwnerLaunchRules, map[int64]apiv3.UnreadPart) {
	out := make(map[int64]*domain.OwnerLaunchRules)
	unread := make(map[int64]apiv3.UnreadPart)
	if s.launchRules == nil {
		return out, unread
	}
	for _, mr := range machines {
		if _, done := out[mr.OwnerUserID]; done {
			continue
		}
		rules, err := s.launchRules(ctx, mr.OwnerUserID)
		if err != nil {
			part := apiv3.UnreadPartInstallations
			var named interface{ UnreadPart() apiv3.UnreadPart }
			if errors.As(err, &named) {
				part = named.UnreadPart()
			}
			unread[mr.OwnerUserID] = part
			logger := s.stores.Logger
			if logger == nil {
				logger = slog.Default()
			}
			logger.WarnContext(ctx, "launch rules of the machines overview could not be read", "error", err)
			out[mr.OwnerUserID] = nil
			continue
		}
		out[mr.OwnerUserID] = &rules
	}
	return out, unread
}

func appendUnreadPart(parts []apiv3.UnreadPart, part apiv3.UnreadPart) []apiv3.UnreadPart {
	for _, existing := range parts {
		if existing == part {
			return parts
		}
	}
	return append(parts, part)
}
