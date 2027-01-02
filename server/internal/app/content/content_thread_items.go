package content

import (
	"context"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) itemBound(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadItemBound, error) {
	if s.stores.ThreadItems == nil || actor.Kind != domain.ActorSession {
		return domain.ThreadItemBound{}, nil
	}
	bound, err := s.stores.ThreadItems.FindThreadItemBound(ctx, threadID, actor.AgentID, actor.SessionID)
	if err != nil {
		return domain.ThreadItemBound{}, domain.Unavailable(err)
	}
	return bound, nil
}

func (s *Service) hiddenItems(ctx context.Context, actor domain.Actor, threadID int64, kind domain.ThreadItemKind, itemIDs []int64) (map[int64]domain.ThreadItem, error) {
	hidden := map[int64]domain.ThreadItem{}
	bound, err := s.itemBound(ctx, actor, threadID)
	if err != nil || bound.IsOpen() || len(itemIDs) == 0 {
		return hidden, err
	}
	items, err := s.stores.ThreadItems.ListThreadItems(ctx, threadID, kind, itemIDs)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	for itemID, item := range items {
		if bound.Hides(item) {
			hidden[itemID] = item
		}
	}
	return hidden, nil
}

func isHiddenItem(hidden map[int64]domain.ThreadItem, itemID int64) bool {
	_, isHidden := hidden[itemID]
	return isHidden
}

func attachmentIDsOf(files []domain.Attachment) []int64 {
	ids := make([]int64, 0, len(files))
	for _, file := range files {
		ids = append(ids, file.ID)
	}
	return ids
}

func documentIDsOf(docs []domain.Document) []int64 {
	ids := make([]int64, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc.ID)
	}
	return ids
}

func (s *Service) decksInReach(ctx context.Context, actor domain.Actor, threadID int64, decks []domain.Deck) ([]domain.Deck, error) {
	ids := make([]int64, 0, len(decks))
	for _, deck := range decks {
		ids = append(ids, deck.ID)
	}
	hidden, err := s.hiddenItems(ctx, actor, threadID, domain.ThreadItemDeck, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(decks, func(deck domain.Deck) bool { return isHiddenItem(hidden, deck.ID) }), nil
}

func (s *Service) CheckThreadItem(ctx context.Context, actor domain.Actor, ref domain.ThreadItemRef, isReading bool) error {
	hidden, err := s.hiddenItems(ctx, actor, ref.ThreadID, ref.Kind, []int64{ref.ID})
	if err != nil {
		return err
	}
	item, isHidden := hidden[ref.ID]
	if !isHidden {
		return nil
	}
	if isReading {
		pins, err := s.openCrewPins(ctx, actor, ref.ThreadID)
		if err != nil {
			return err
		}
		if item.IsPinnedBy(pins) {
			return nil
		}
	}
	return ref.NotFound()
}

func (s *Service) checkDeckReachable(ctx context.Context, actor domain.Actor, deckID int64) error {
	if s.stores.ThreadItems == nil || actor.Kind != domain.ActorSession {
		return nil
	}
	isReachable, err := s.stores.ThreadItems.IsDeckReachable(ctx, actor.AgentID, actor.SessionID, deckID)
	if err != nil {
		return domain.Unavailable(err)
	}
	if !isReachable {
		return domain.ThreadItemRef{Kind: domain.ThreadItemDocument, ID: deckID}.NotFound()
	}
	return nil
}
