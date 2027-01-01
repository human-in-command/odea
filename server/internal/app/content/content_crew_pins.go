package content

import (
	"context"
	"errors"
	"slices"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) openCrewPins(ctx context.Context, actor domain.Actor, threadID int64) ([]domain.CrewPinReading, error) {
	if s.stores.CrewPins == nil {
		return nil, nil
	}
	readings, err := s.stores.CrewPins.ListCrewPins(ctx, threadID, actor.SessionID)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	return domain.OpenCrewPins(readings, actor), nil
}

func (s *Service) pinnedDeckForRound(ctx context.Context, actor domain.Actor, threadID int64, named []int64, includeArchived bool, round int) (domain.Deck, []domain.DeckRoundSummary, error) {
	pins, err := s.openCrewPins(ctx, actor, threadID)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	index := slices.IndexFunc(pins, func(pin domain.CrewPinReading) bool { return slices.Contains(named, pin.DocumentID) })
	if index < 0 {
		return domain.Deck{}, nil, domain.NotFound(apiv3.CodeNotFound, "Deck not found.", "Verify the deck ID.")
	}
	deck, rounds, err := s.stores.Decks.GetDeckForRound(ctx, pins[index].SourceThreadID, pins[index].DocumentID, includeArchived, round)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	deck, err = s.readThroughPin(ctx, actor, threadID, pins[index], deck)
	return deck, rounds, err
}

func (s *Service) readThroughPin(ctx context.Context, actor domain.Actor, threadID int64, pin domain.CrewPinReading, deck domain.Deck) (domain.Deck, error) {
	deck = pin.AsReadOnly(deck)
	if err := s.enrichDeckForActor(ctx, actor, threadID, &deck); err != nil {
		return domain.Deck{}, err
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, threadID, []int64{pin.SourceThreadID})
	if err != nil {
		return domain.Deck{}, err
	}
	if !readable[pin.SourceThreadID] {
		deck = pin.HideSource(deck, threadID)
	}
	return deck, nil
}

func (s *Service) listPinnedDecks(ctx context.Context, actor domain.Actor, threadID int64, linked []domain.Deck, includeArchived bool) ([]domain.Deck, error) {
	pins, err := s.openCrewPins(ctx, actor, threadID)
	if err != nil {
		return nil, err
	}
	var pinned []domain.Deck
	for _, pin := range pins {
		if slices.ContainsFunc(linked, func(deck domain.Deck) bool { return deck.ID == pin.DocumentID }) {
			continue
		}
		deck, err := s.stores.Decks.GetDeck(ctx, pin.SourceThreadID, pin.DocumentID, false)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && deck.ArchivedAt != nil && !includeArchived) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if deck, err = s.readThroughPin(ctx, actor, threadID, pin, deck); err != nil {
			return nil, err
		}
		deck.Blocks, deck.GlobalRemarks = nil, nil
		pinned = append(pinned, deck)
	}
	return pinned, nil
}

func (s *Service) ReadAttachmentMetadata(ctx context.Context, actor domain.Actor, threadID, attID int64) (domain.Attachment, error) {
	att, refusal := s.GetAttachmentMetadata(ctx, actor, threadID, attID)
	var missing *domain.Refusal
	if refusal == nil || !errors.As(refusal, &missing) || missing.Code != apiv3.CodeAttachmentMissing {
		return att, refusal
	}
	pins, err := s.openCrewPins(ctx, actor, threadID)
	if err != nil {
		return domain.Attachment{}, err
	}
	for _, pin := range pins {
		deck, err := s.stores.Decks.GetDeck(ctx, pin.SourceThreadID, pin.DocumentID, false)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return domain.Attachment{}, err
		}
		if !domain.BlocksCarryAttachment(deck.Blocks, attID) {
			continue
		}
		att, err := s.stores.Attachments.GetAttachment(ctx, pin.SourceThreadID, attID)
		if err != nil {
			return domain.Attachment{}, err
		}
		return att, s.decryptAttachment(&att)
	}
	return domain.Attachment{}, refusal
}
