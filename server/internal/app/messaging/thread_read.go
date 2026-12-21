package messaging

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

// LoadVisibleThread returns the thread metadata visible to userID, or
// domain.ErrNotFound when the thread does not exist or is not visible.
func (s *Service) LoadVisibleThread(ctx context.Context, userID, threadID int64) (messagingports.VisibleThreadMeta, error) {
	if s == nil || s.stores.ThreadRead == nil {
		return messagingports.VisibleThreadMeta{}, domain.NotFound(apiv3.CodeNotFound, "Thread was not found.", "Verify the thread ID.")
	}
	m, err := s.stores.ThreadRead.LoadVisibleThread(ctx, threadID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return messagingports.VisibleThreadMeta{}, domain.NotFound(apiv3.CodeNotFound, "Thread was not found.", "Verify the thread ID.")
		}
		return messagingports.VisibleThreadMeta{}, err
	}
	return m, nil
}
