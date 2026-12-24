package content

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// SetDeckQuestion writes what a deck asks, or removes it with nil. It takes the same
// rights as editing a panel of the deck, and returns the deck as it now reads.
func (s *Service) SetDeckQuestion(ctx context.Context, actor domain.Actor, threadID, deckID int64, raw *string) (domain.Deck, error) {
	if _, _, _, err := s.requireThreadWriter(ctx, actor, threadID); err != nil {
		return domain.Deck{}, err
	}
	question, ref := domain.ValidateDeckQuestion(raw)
	if ref != nil {
		return domain.Deck{}, ref
	}
	resolved := deckID
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		cur, err := s.getDeckResolvingLegacy(txCtx, threadID, deckID, true)
		if err != nil {
			return err
		}
		resolved = cur.ID
		if cur.ArchivedAt != nil {
			return domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
		}
		if err := s.checkDeckEditableInThreadTx(txCtx, actor, threadID, resolved, false); err != nil {
			return err
		}
		if !sameQuestion(cur.Question, question) {
			if _, err := s.stores.DeckLifecycle.OpenNextRoundIfReviewed(txCtx, resolved); err != nil {
				return err
			}
		}
		return s.stores.DeckMetadata.SetDeckQuestion(txCtx, resolved, question)
	})
	if err != nil {
		return domain.Deck{}, err
	}
	return s.GetDeck(ctx, actor, threadID, resolved, false)
}

func sameQuestion(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// DeckWaits says whose move each deck waits for and how many decisions it asks, for many
// decks at once: one read of their blocks and open remarks, then the rules of the domain. filed tells which decks the
// reader has filed as they stand: a deck re-delivered after filing is not filed. Decks that
// cannot wait for anyone are not read.
func (s *Service) DeckWaits(ctx context.Context, decks []domain.Deck, filed map[int64]bool) (map[int64]domain.DeckWait, error) {
	out := make(map[int64]domain.DeckWait, len(decks))
	var reads []domain.Deck
	for _, dk := range decks {
		if filed[dk.ID] || !domain.DeckTurnNeedsBlocks(domain.DeckState(dk.State), dk.Round, dk.Audience, dk.ArchivedAt != nil) {
			out[dk.ID] = domain.DeckWait{Turn: domain.DeckTurnNone}
			continue
		}
		reads = append(reads, dk)
	}
	if len(reads) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(reads))
	for _, dk := range reads {
		ids = append(ids, dk.ID)
	}
	facts, err := s.stores.Decks.ListDeckTurnFacts(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, dk := range reads {
		f := facts[dk.ID]
		dk.Blocks = f.Blocks
		dk.GlobalRemarks = f.GlobalRemarks
		out[dk.ID] = domain.DeckWait{
			Turn:      domain.DeckTurnOf(domain.DeckTurnInputOf(dk, false)),
			Decisions: domain.DeckDecisions(dk.Blocks),
		}
	}
	return out, nil
}

// DeckTurn says whose move a deck waits for, for the actor reading it. blocksLoaded
// tells that deck carries its blocks and remarks; otherwise they are read only when the
// turn can be other than none.
func (s *Service) DeckTurn(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, blocksLoaded bool) (domain.DeckTurn, error) {
	state := domain.DeckState(deck.State)
	if !domain.DeckTurnNeedsBlocks(state, deck.Round, deck.Audience, deck.ArchivedAt != nil) {
		return domain.DeckTurnNone, nil
	}
	if !blocksLoaded {
		full, err := s.GetDeck(ctx, actor, threadID, deck.ID, false)
		if err != nil {
			return domain.DeckTurnNone, err
		}
		deck = full
	}
	filed := false
	if actor.UserID > 0 {
		read, found, err := s.stores.DeckReads.GetDeckReadState(ctx, actor.UserID, deck.ID)
		if err != nil {
			return domain.DeckTurnNone, err
		}
		filed = found && read.FiledAt != nil
	}
	return domain.DeckTurnOf(domain.DeckTurnInputOf(deck, filed)), nil
}
