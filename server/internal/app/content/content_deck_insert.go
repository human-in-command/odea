package content

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AddDeckSection inserts a section block and its initial version at the
// requested position within a transaction.
func (s *Service) AddDeckSection(
	ctx context.Context,
	actor domain.Actor,
	deck domain.Deck,
	threadID, humanAgentID int64,
	content string,
	after *int64,
) (int64, error) {
	now := s.clock.Now().UTC()
	var blockID int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		lock, err := s.stores.DeckSectionInserts.LockDeckAttachmentForSection(txCtx, deck.ID, threadID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the deck ID.")
			}
			return err
		}
		if err := s.checkLockedDeckEditableInThread(txCtx, actor, threadID, lock); err != nil {
			return err
		}
		pos, err := s.computeDeckInsertPosition(txCtx, deck.ID, after)
		if err != nil {
			return err
		}
		if err := s.stores.DeckSectionInserts.ShiftDeckBlocksForSection(txCtx, deck.ID, pos); err != nil {
			return err
		}
		originThreadID := deck.OriginThreadID
		if originThreadID <= 0 {
			originThreadID = deck.ThreadID
		}
		id, err := s.stores.DeckSectionInserts.InsertSectionBlock(txCtx, deck.ID, originThreadID, pos, content, humanAgentID, now)
		if err != nil {
			return err
		}
		if err := s.stores.DeckSectionInserts.InsertSectionBlockVersion(txCtx, id, content, pos, humanAgentID, now); err != nil {
			return err
		}
		blockID = id
		return nil
	})
	if err != nil {
		return 0, err
	}
	return blockID, nil
}

func (s *Service) computeDeckInsertPosition(ctx context.Context, deckID int64, after *int64) (int, error) {
	if after == nil {
		maxPos, err := s.stores.DeckSectionInserts.GetDeckMaxBlockPosition(ctx, deckID)
		if err != nil {
			return 0, err
		}
		return maxPos + 1, nil
	}
	if *after == 0 {
		return 1, nil
	}
	afterPos, err := s.stores.DeckSectionInserts.GetDeckPanelMaxPositionAfter(ctx, deckID, *after)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, domain.NotFound(apiv3.CodeNotFound, "Reference block not found in this deck.", "Verify the 'after' block ID.")
		}
		return 0, err
	}
	return afterPos + 1, nil
}
