package app

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// LoadVisibleThread returns the thread metadata visible to userID, or
// domain.ErrNotFound when the thread does not exist or is not visible.
func (s *MessagingService) LoadVisibleThread(ctx context.Context, userID, threadID int64) (ports.VisibleThreadMeta, error) {
	if s == nil || s.repo == nil {
		return ports.VisibleThreadMeta{}, domain.NotFound(apiv3.CodeNotFound, "Thread was not found.", "Verify the thread ID.")
	}
	m, err := s.repo.LoadVisibleThread(ctx, threadID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ports.VisibleThreadMeta{}, domain.NotFound(apiv3.CodeNotFound, "Thread was not found.", "Verify the thread ID.")
		}
		return ports.VisibleThreadMeta{}, err
	}
	return m, nil
}
