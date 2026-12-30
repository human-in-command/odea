package content

import (
	"context"

	"odea/server/internal/domain"
)

// SetBlockFavorite records the human's favorite mark on a panel, or removes it.
// It posts no message and wakes nobody: the next send tells it. It returns the deck
// with its favorites as they stand.
func (s *Service) SetBlockFavorite(ctx context.Context, actor domain.Actor, threadID, blockID int64, favorite bool) (domain.Deck, error) {
	if err := s.requireVerdictThread(ctx, actor, threadID); err != nil {
		return domain.Deck{}, err
	}
	var deck domain.Deck
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		blk, err := s.stores.Blocks.GetBlock(txCtx, threadID, blockID)
		if err != nil {
			return mapBlockNotFound(err)
		}
		_, now, err := s.lockDeckThenClock(txCtx, blk.DeckID)
		if err != nil {
			return err
		}
		if _, _, err := s.blockForVerdict(txCtx, threadID, blockID, false); err != nil {
			return err
		}
		humanAgentID, err := s.stores.ThreadAgents.EnsureHumanAgent(txCtx, actor.UserID, actor.UserLogin, now)
		if err != nil {
			return err
		}
		if deck, err = s.stores.Decks.GetDeck(txCtx, threadID, blk.DeckID, false); err != nil {
			return err
		}
		marks, changed, refusal := domain.SetFavorite(deck.Blocks, deck.Favorites, blockID, favorite, humanAgentID, now)
		if refusal != nil {
			return refusal
		}
		if !changed {
			return nil
		}
		deck.Favorites = marks
		domain.ApplyFavorites(deck.Blocks, marks)
		return s.stores.DeckFavorites.ReplaceDeckFavorites(txCtx, deck.ID, marks)
	})
	if err != nil {
		return domain.Deck{}, err
	}
	return deck, nil
}
