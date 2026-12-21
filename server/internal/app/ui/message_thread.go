package ui

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ResolveUIMessageThread resolves a message ID to the thread ID visible to the
// authenticated UI operator, returning ErrNotFound when missing or invisible.
func (s *Service) ResolveUIMessageThread(ctx context.Context, actor domain.Actor, messageID int64) (int64, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return 0, err
	}
	threadID, err := s.stores.MessageThread.ResolveVisibleMessageThread(ctx, messageID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, domain.NotFound(apiv3.CodeNotFound, "Message not found.", "Verify the message ID.")
		}
		return 0, err
	}
	return threadID, nil
}

// ResolveUIDeckThread resolves a unified document (deck) ID to the highest-priority
// thread ID visible to the authenticated UI operator, returning ErrNotFound when
// missing or invisible.
func (s *Service) ResolveUIDeckThread(ctx context.Context, actor domain.Actor, deckID int64) (int64, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return 0, err
	}
	threadID, err := s.stores.MessageThread.ResolveVisibleDeckThread(ctx, deckID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return 0, err
	}
	return threadID, nil
}
